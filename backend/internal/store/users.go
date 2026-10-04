package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey/backend/internal/model"
)

const userColumns = "u.id, u.email, u.password_hash, u.first_name, u.last_name, u.display_name, " +
	"u.status, u.locale, u.password_changed_at, u.last_login_at, u.invited_by, u.disabled_at, u.organization_id, u.created_at, u.updated_at, " +
	photoVersionExpr + " AS photo_version"

// photoVersionExpr is the version string in a user's photoUrl: the first four
// bytes of their photo's SHA-256 in hex, or NULL when they have no photo. It
// is a correlated subquery, so a user row can never be doubled by it, and it
// must produce exactly what model.PhotoVersion does (a store test runs both).
const photoVersionExpr = `(SELECT encode(substring(ph.sha256 FROM 1 FOR 4), 'hex')
    FROM user_photos ph WHERE ph.user_id = u.id)`

// instanceRoleExpr is the role a user's instance membership carries, or the
// empty string when they hold none. It is a correlated subquery rather than a
// join so that a user row can never be doubled by one.
//
// A temporary assignment is filtered here by its window, never by a job: the
// planned cleanup job is housekeeping for long-expired rows, and
// this filter stays as the enforcement, so access never depends on it running.
// The moment the window is compared against is bound to at (a placeholder such
// as "$1") rather than read from the database, so that one request sees one
// clock, here and in every other expiry filter.
// A role a group carries applies to the people in it, so the role in force is
// the one their own membership names or the one a group of theirs does,
// whichever sorts first — 'admin' before 'member', so the wider of the two
// wins. The role a person holds themselves is what PATCH writes; this is what
// they may do.
func instanceRoleExpr(at string) string {
	return `COALESCE((
    SELECT mr.role FROM memberships m
    JOIN membership_roles mr ON mr.membership_id = m.id
    WHERE (m.user_id = u.id OR m.group_id IN (SELECT gm.group_id FROM group_members gm WHERE gm.user_id = u.id))
    AND ` + instanceScope + ` AND ` + liveRole(at) + `
    ORDER BY mr.role LIMIT 1), '')`
}

// inviteExpiryExpr is when the user's outstanding invitation runs out, or
// NULL when they have none. Expiry is a filter in the query, as above.
func inviteExpiryExpr(at string) string {
	return `(
    SELECT t.expires_at FROM user_action_tokens t
    WHERE t.user_id = u.id AND t.purpose = 'invite' AND t.used_at IS NULL AND t.expires_at > ` + at + `)`
}

// userWithRoleColumns is the user row plus the two expiry-filtered columns
// above, both comparing against the moment bound to at.
func userWithRoleColumns(at string) string {
	return userColumns + ", " + instanceRoleExpr(at) + " AS instance_role, " +
		inviteExpiryExpr(at) + " AS invite_expires_at"
}

// UserFilter narrows a user listing. Empty fields do not filter.
type UserFilter struct {
	Status model.UserStatus
	Role   string
	// Search matches a substring of the email or of any of the names.
	Search string
	// Owner keeps the people one organization owns, or the instance-level
	// ones.
	Owner OwnerFilter
}

// UserCursorKey is the sort key a user listing pages on. Emails are unique,
// so nothing more is needed to make the listing advance.
func UserCursorKey(u model.UserWithRole) string { return u.Email }

// CountUsers returns how many user rows exist. Setup is allowed only at zero.
func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, "SELECT count(*) FROM users").Scan(&n)
	return n, wrapErr(err)
}

// CountUsersByStatus returns how many user rows are in each status. Every
// status is present, with zero where nobody is in it, so a gauge does not go
// stale at a value nobody holds any more. It is a plain total per state: no
// label carries a person.
func (s *Store) CountUsersByStatus(ctx context.Context) (map[model.UserStatus]int, error) {
	rows, err := s.pool.Query(ctx, "SELECT status, count(*) FROM users GROUP BY status")
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()
	counts := map[model.UserStatus]int{model.UserInvited: 0, model.UserActive: 0, model.UserDisabled: 0}
	for rows.Next() {
		var status model.UserStatus
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return nil, wrapErr(err)
		}
		counts[status] = n
	}
	return counts, wrapErr(rows.Err())
}

// CreateFirstUser inserts the first user, and the instance membership that
// gives them role, if and only if the table is empty. It returns ErrConflict
// when a user already exists. A transaction-scoped advisory lock serialises
// concurrent setup calls so exactly one wins.
func (s *Store) CreateFirstUser(ctx context.Context, email, passwordHash, firstName, lastName, role string) (model.User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.User{}, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('users_setup'))"); err != nil {
		return model.User{}, wrapErr(err)
	}
	var n int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM users").Scan(&n); err != nil {
		return model.User{}, wrapErr(err)
	}
	if n > 0 {
		return model.User{}, ErrConflict
	}
	rows, err := tx.Query(ctx,
		"INSERT INTO users AS u (email, password_hash, first_name, last_name, status, password_changed_at) "+
			"VALUES ($1, $2, $3, $4, $5, now()) RETURNING "+userColumns,
		email, passwordHash, firstName, lastName, model.UserActive)
	if err != nil {
		return model.User{}, wrapErr(err)
	}
	u, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.User])
	if err != nil {
		return model.User{}, wrapErr(err)
	}
	if err := insertInstanceMembership(ctx, tx, u.ID, role); err != nil {
		return model.User{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.User{}, wrapErr(err)
	}
	return u, nil
}

// CreateInvitedUser inserts a person who has not signed in yet: no password
// hash, status invited, and the instance membership they were invited with.
// ErrConflict when the address is taken.
func (s *Store) CreateInvitedUser(ctx context.Context, email, role string, invitedBy uuid.UUID) (model.User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.User{}, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx,
		"INSERT INTO users AS u (email, first_name, last_name, status, invited_by) VALUES ($1, '', '', $2, $3) RETURNING "+userColumns,
		email, model.UserInvited, invitedBy)
	if err != nil {
		return model.User{}, wrapErr(err)
	}
	u, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.User])
	if err != nil {
		return model.User{}, wrapErr(err)
	}
	if err := insertInstanceMembership(ctx, tx, u.ID, role); err != nil {
		return model.User{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.User{}, wrapErr(err)
	}
	return u, nil
}

// CreateOwnedUser inserts a person an organization owns who has not signed in
// yet: status invited, the organization on the row, and their home membership
// of it carrying role, all in one transaction. They get no instance
// membership: an owned person holds nothing on the instance. ErrConflict when
// the address is taken.
func (s *Store) CreateOwnedUser(ctx context.Context, email string, org uuid.UUID, role string, invitedBy uuid.UUID) (model.User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.User{}, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	u, err := insertOwnedUser(ctx, tx, email, org, role, invitedBy)
	if err != nil {
		return model.User{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.User{}, wrapErr(err)
	}
	return u, nil
}

// insertOwnedUser writes an invited person an organization owns and their
// home membership, inside the caller's transaction.
func insertOwnedUser(ctx context.Context, tx pgx.Tx, email string, org uuid.UUID, role string, invitedBy uuid.UUID) (model.User, error) {
	rows, err := tx.Query(ctx,
		"INSERT INTO users AS u (email, first_name, last_name, status, invited_by, organization_id) VALUES ($1, '', '', $2, $3, $4) RETURNING "+userColumns,
		email, model.UserInvited, invitedBy, org)
	if err != nil {
		return model.User{}, wrapErr(err)
	}
	u, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.User])
	if err != nil {
		return model.User{}, wrapErr(err)
	}
	if _, err := insertOrganizationMembership(ctx, tx, org, personSubject(u.ID), []NewRole{{Role: role}}); err != nil {
		return model.User{}, err
	}
	return u, nil
}

// GetUserByEmail looks a user up by exact (lowercased) email.
func (s *Store) GetUserByEmail(ctx context.Context, email string) (model.User, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+userColumns+" FROM users u WHERE u.email = $1", email)
	if err != nil {
		return model.User{}, wrapErr(err)
	}
	u, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.User])
	return u, wrapErr(err)
}

// GetUser looks a user up by id.
func (s *Store) GetUser(ctx context.Context, id uuid.UUID) (model.User, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+userColumns+" FROM users u WHERE u.id = $1", id)
	if err != nil {
		return model.User{}, wrapErr(err)
	}
	u, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.User])
	return u, wrapErr(err)
}

// GetUsersByID returns the users with these ids, in email order. It is how a
// listing of something else names the people its rows point at — who holds a
// grant, who made it — without asking once per row.
func (s *Store) GetUsersByID(ctx context.Context, ids []uuid.UUID) ([]model.User, error) {
	if len(ids) == 0 {
		return []model.User{}, nil
	}
	rows, err := s.pool.Query(ctx, "SELECT "+userColumns+" FROM users u WHERE u.id = ANY($1) ORDER BY u.email", ids)
	if err != nil {
		return nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[model.User])
	return list, wrapErr(err)
}

// GetUserWithRole is GetUser plus the instance role and invitation expiry the
// administrative views show, as they stand at at.
func (s *Store) GetUserWithRole(ctx context.Context, id uuid.UUID, at time.Time) (model.UserWithRole, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+userWithRoleColumns("$2")+" FROM users u WHERE u.id = $1", id, at)
	if err != nil {
		return model.UserWithRole{}, wrapErr(err)
	}
	u, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.UserWithRole])
	return u, wrapErr(err)
}

// ListUsers returns one page of users in email order, narrowed by the filter, and how many users the filter
// selects across every page.
func (s *Store) ListUsers(ctx context.Context, f UserFilter, page PageQuery, at time.Time) (Paged[model.UserWithRole], error) {
	l := newListing("users u")
	if f.Status != "" {
		l.where("u.status = " + l.bind(f.Status))
	}
	if f.Role != "" {
		l.where(instanceRoleExpr(l.bind(at)) + " = " + l.bind(f.Role))
	}
	l.where(searchAny(f.Search, &l.args, "u.email", "u.first_name", "u.last_name", "u.display_name"),
		f.Owner.predicate("u.organization_id", &l.args))
	sel := func(args *[]any) string {
		*args = append(*args, at)
		return userWithRoleColumns(fmt.Sprintf("$%d", len(*args)))
	}
	return listPage(ctx, s, l, sel, "u.email", afterOne("u.email", page.After), page,
		pgx.RowToStructByName[model.UserWithRole])
}

// SearchUsers is the directory lookup: at most limit users whose name starts
// with the query or whose email is exactly it, active and invited alike, among
// the people scope lets the caller find. The scope is a predicate in the
// query, so nobody outside it is ever fetched.
func (s *Store) SearchUsers(ctx context.Context, query string, limit int, at time.Time, scope DirectoryScope) ([]model.UserWithRole, error) {
	args := []any{model.UserDisabled, strings.ToLower(query), escapeLike(query) + "%", limit, at}
	pred := scope.predicate(&args)
	rows, err := s.pool.Query(ctx,
		"SELECT "+userWithRoleColumns("$5")+" FROM users u WHERE u.status <> $1 AND ("+
			"u.email = $2 OR u.first_name ILIKE $3 ESCAPE '\\' OR u.last_name ILIKE $3 ESCAPE '\\' OR u.display_name ILIKE $3 ESCAPE '\\') "+
			"AND "+pred+" ORDER BY u.email LIMIT $4", args...)
	if err != nil {
		return nil, wrapErr(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[model.UserWithRole])
	return list, wrapErr(err)
}

// UpdateUserPassword replaces the stored hash and records when, and in the
// same statement deletes the password-reset link the user holds, spent or
// not, so that a link mailed before the password was set cannot set it again
// after. ErrNotFound if the user is gone.
func (s *Store) UpdateUserPassword(ctx context.Context, id uuid.UUID, passwordHash string, at time.Time) error {
	tag, err := s.pool.Exec(ctx,
		"WITH links AS (DELETE FROM user_action_tokens WHERE user_id = $1 AND purpose = $4) "+
			"UPDATE users SET password_hash = $2, password_changed_at = $3 WHERE id = $1",
		id, passwordHash, at, model.PurposePasswordReset)
	if err != nil {
		return wrapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// UserPatch changes a user's profile. A nil field is left alone; an empty
// DisplayName clears it, which is how the first and last name come back.
type UserPatch struct {
	Email       *string
	FirstName   *string
	LastName    *string
	DisplayName *string
	// Locale is written only when SetLocale is true, and a nil Locale then
	// clears it: choosing no language is a change of its own, so it cannot be
	// expressed by a nil pointer alone.
	SetLocale bool
	Locale    *string
}

// UpdateUser changes what the patch names. ErrNotFound if the user is gone,
// ErrConflict if the new address is taken.
func (s *Store) UpdateUser(ctx context.Context, id uuid.UUID, in UserPatch) (model.User, error) {
	rows, err := s.pool.Query(ctx,
		"UPDATE users AS u SET email = COALESCE($2, u.email), first_name = COALESCE($3, u.first_name), "+
			"last_name = COALESCE($4, u.last_name), display_name = COALESCE($5, u.display_name), "+
			"locale = CASE WHEN $6 THEN $7 ELSE u.locale END WHERE u.id = $1 RETURNING "+userColumns,
		id, in.Email, in.FirstName, in.LastName, in.DisplayName, in.SetLocale, in.Locale)
	if err != nil {
		return model.User{}, wrapErr(err)
	}
	u, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.User])
	return u, wrapErr(err)
}

// ActivateUser is what accepting an invitation writes: the names, the first
// password, and the status that lets them sign in. ErrNotFound when the row
// is no longer invited, so two accepts of one link cannot both win.
func (s *Store) ActivateUser(ctx context.Context, id uuid.UUID, firstName, lastName, passwordHash string, at time.Time) (model.User, error) {
	rows, err := s.pool.Query(ctx,
		"UPDATE users AS u SET first_name = $2, last_name = $3, password_hash = $4, password_changed_at = $6, status = $5, "+
			"disabled_at = NULL, last_login_at = $6 WHERE u.id = $1 AND u.status = $7 RETURNING "+userColumns,
		id, firstName, lastName, passwordHash, model.UserActive, at, model.UserInvited)
	if err != nil {
		return model.User{}, wrapErr(err)
	}
	u, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.User])
	return u, wrapErr(err)
}

// TouchUserLogin records a successful sign-in.
func (s *Store) TouchUserLogin(ctx context.Context, id uuid.UUID, at time.Time) error {
	_, err := s.pool.Exec(ctx, "UPDATE users SET last_login_at = $2 WHERE id = $1", id, at)
	return wrapErr(err)
}

// DisableUser turns an account off and, in the same transaction, revokes
// every token it holds and removes the CLI logins it approved but nobody has
// claimed, so nothing issued before the disable can still be used. A login
// request that is still pending belongs to no user yet and has nothing to
// revoke. It returns the user as it now stands.
func (s *Store) DisableUser(ctx context.Context, id uuid.UUID, at time.Time) (model.User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.User{}, wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx,
		"UPDATE users AS u SET status = $2, disabled_at = $3 WHERE u.id = $1 RETURNING "+userColumns,
		id, model.UserDisabled, at)
	if err != nil {
		return model.User{}, wrapErr(err)
	}
	u, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.User])
	if err != nil {
		return model.User{}, wrapErr(err)
	}
	if _, err := revokeUserSessions(ctx, tx, id, at); err != nil {
		return model.User{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.User{}, wrapErr(err)
	}
	return u, nil
}

// EnableUser turns an account back on. Someone who never accepted their
// invitation goes back to invited rather than to active, because there is
// still no password to sign in with; everyone else becomes active again with
// their memberships and history untouched.
func (s *Store) EnableUser(ctx context.Context, id uuid.UUID) (model.User, error) {
	rows, err := s.pool.Query(ctx,
		"UPDATE users AS u SET status = CASE WHEN u.password_hash IS NULL THEN $2 ELSE $3 END, disabled_at = NULL "+
			"WHERE u.id = $1 RETURNING "+userColumns,
		id, model.UserInvited, model.UserActive)
	if err != nil {
		return model.User{}, wrapErr(err)
	}
	u, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[model.User])
	return u, wrapErr(err)
}

// AnonymiseUser is what deleting a person does: the row stays, because secret
// versions and audit lines point at it, but everything identifying goes. The
// address is replaced with an unroutable placeholder, the names and the hash
// are cleared, memberships, single-use links and the profile photo are
// removed and every token is revoked, all in one transaction. The
// organization that owned them lets go of the row too: a tombstone holds
// nothing, and it must not keep the organization from being emptied.
func (s *Store) AnonymiseUser(ctx context.Context, id uuid.UUID, placeholderEmail string, at time.Time) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return wrapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx,
		"UPDATE users SET email = $2, first_name = '', last_name = '', display_name = '', password_hash = NULL, "+
			"password_changed_at = NULL, locale = NULL, status = $3, disabled_at = $4, invited_by = NULL, organization_id = NULL WHERE id = $1",
		id, placeholderEmail, model.UserDisabled, at)
	if err != nil {
		return wrapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, "DELETE FROM memberships WHERE user_id = $1", id); err != nil {
		return wrapErr(err)
	}
	// Being in a group is access like any other, and the row stays, so the
	// cascade on the member never fires: it goes here with the memberships.
	if _, err := tx.Exec(ctx, "DELETE FROM group_members WHERE user_id = $1", id); err != nil {
		return wrapErr(err)
	}
	// The row stays, so the cascade on the holder never fires: what the person
	// was granted on the instance goes here, with their memberships.
	if _, err := tx.Exec(ctx, "DELETE FROM instance_privileges WHERE user_id = $1", id); err != nil {
		return wrapErr(err)
	}
	if _, err := tx.Exec(ctx, "DELETE FROM user_action_tokens WHERE user_id = $1", id); err != nil {
		return wrapErr(err)
	}
	// The row itself stays, so the cascade on user_photos never fires; a
	// picture of the person is exactly what anonymising has to remove.
	if _, err := tx.Exec(ctx, "DELETE FROM user_photos WHERE user_id = $1", id); err != nil {
		return wrapErr(err)
	}
	// Nor does the cascade on their second factors, and a credential is the
	// last thing a deleted account should keep: the sealed authenticator
	// secret, the registered passkeys and the recovery code hashes go with the
	// password. Any half-finished sign-in goes too, once, in
	// revokeUserSessions below, which is where a challenge goes on every path
	// that revokes every session.
	for _, table := range []string{"user_totp", "user_passkeys", "user_recovery_codes"} {
		if _, err := tx.Exec(ctx, "DELETE FROM "+table+" WHERE user_id = $1", id); err != nil { //nolint:gosec // table is one of the three literals above
			return wrapErr(err)
		}
	}
	if _, err := revokeUserSessions(ctx, tx, id, at); err != nil {
		return err
	}
	return wrapErr(tx.Commit(ctx))
}

// revokeUserSessions revokes every live token of a user and drops the CLI
// logins they approved and the half-finished sign-ins they left behind,
// inside the caller's transaction. A challenge goes with the sessions
// wherever every one of them is revoked: whatever the reason — a reset, a
// changed address, a disable — nothing started before it may still finish.
// It returns how many tokens it revoked.
func revokeUserSessions(ctx context.Context, tx pgx.Tx, id uuid.UUID, at time.Time) (int64, error) {
	tag, err := tx.Exec(ctx,
		"UPDATE access_tokens SET revoked_at = $3 WHERE principal_type = $1 AND principal_id = $2 AND revoked_at IS NULL",
		model.PrincipalUser, id, at)
	if err != nil {
		return 0, wrapErr(err)
	}
	if _, err := tx.Exec(ctx, "DELETE FROM cli_logins WHERE approved_by = $1", id); err != nil {
		return 0, wrapErr(err)
	}
	if _, err := tx.Exec(ctx, "DELETE FROM auth_challenges WHERE user_id = $1", id); err != nil {
		return 0, wrapErr(err)
	}
	return tag.RowsAffected(), nil
}

// getPrincipal loads the row a principal points at.
func (s *Store) getPrincipal(ctx context.Context, p model.Principal) (*model.User, *model.Identity, error) {
	switch p.Type {
	case model.PrincipalUser:
		u, err := s.GetUser(ctx, p.ID)
		if err != nil {
			return nil, nil, err
		}
		return &u, nil, nil
	case model.PrincipalIdentity:
		i, err := s.GetIdentity(ctx, p.ID)
		if err != nil {
			return nil, nil, err
		}
		return nil, &i, nil
	}
	return nil, nil, fmt.Errorf("%w: unknown principal type %q", errors.ErrUnsupported, p.Type)
}
