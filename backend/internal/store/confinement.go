package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// Confinement is what makes owning a principal mean something: a user, an
// identity or a group an organization owns holds memberships only in that
// organization and on its projects, and sits only in its groups; an
// instance-level group holds only instance-level principals; only
// instance-level users and groups hold an instance membership or an instance
// privilege. The rule is model.Confine. It is asked here, on every write that
// attaches a principal somewhere, inside that write's transaction, with the
// principal's row and the place's owner locked against a transfer or a move
// running beside it, so it holds whatever runs above the store and whether
// organizations are on or off.
//
// An instance-level principal attached inside an organization is an external
// member, which the organization's policy may refuse; it is not
// retroactive, so turning external members off removes nobody.

// Place is where a write attaches a principal: the instance itself, an
// organization, a project or a group. Exactly one is meant.
type Place struct {
	Instance     bool
	Organization *uuid.UUID
	Project      *uuid.UUID
	Group        *uuid.UUID
}

// InstancePlace is the instance itself: an instance membership or privilege.
func InstancePlace() Place { return Place{Instance: true} }

// OrganizationPlace is an organization's own membership.
func OrganizationPlace(id uuid.UUID) Place { return Place{Organization: &id} }

// ProjectPlace is a project's membership.
func ProjectPlace(id uuid.UUID) Place { return Place{Project: &id} }

// GroupPlace is a seat in a group.
func GroupPlace(id uuid.UUID) Place { return Place{Group: &id} }

// rowQuerier is what both a pool and a transaction answer, so one function
// reads a row either way.
type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// placeOwner is the organization that owns a place, nil for an instance-level
// one or the instance. With lock the row is held FOR SHARE until the
// transaction ends, so a project cannot move out from under the write.
func placeOwner(ctx context.Context, q rowQuerier, place Place, lock bool) (*uuid.UUID, error) {
	suffix := ""
	if lock {
		suffix = " FOR SHARE"
	}
	var owner *uuid.UUID
	switch {
	case place.Instance:
		return nil, nil
	case place.Organization != nil:
		var id uuid.UUID
		if err := q.QueryRow(ctx, "SELECT id FROM organizations WHERE id = $1"+suffix, *place.Organization).Scan(&id); err != nil {
			return nil, wrapErr(err)
		}
		return &id, nil
	case place.Project != nil:
		err := q.QueryRow(ctx, "SELECT organization_id FROM projects WHERE id = $1"+suffix, *place.Project).Scan(&owner)
		return owner, wrapErr(err)
	case place.Group != nil:
		err := q.QueryRow(ctx, "SELECT organization_id FROM groups WHERE id = $1"+suffix, *place.Group).Scan(&owner)
		return owner, wrapErr(err)
	}
	return nil, fmt.Errorf("%w: a place names nothing", errors.ErrUnsupported)
}

// principalTable is the table a subject's row lives in, chosen from its kind
// here rather than from anything a request carried.
func principalTable(subject model.Subject) (string, bool) {
	switch subject.Kind {
	case string(model.PrincipalUser):
		return "users", true
	case string(model.PrincipalIdentity):
		return "identities", true
	case model.SubjectGroup:
		return "groups", true
	}
	return "", false
}

// principalOwner is the organization that owns a principal, nil for an
// instance-level one. With lock the row is held FOR SHARE, which is what a
// transfer's FOR UPDATE waits for: a write and a transfer of the same
// principal never interleave.
func principalOwner(ctx context.Context, q rowQuerier, subject model.Subject, lock bool) (*uuid.UUID, error) {
	table, ok := principalTable(subject)
	if !ok {
		return nil, ErrNotFound
	}
	suffix := ""
	if lock {
		suffix = " FOR SHARE"
	}
	var owner *uuid.UUID
	err := q.QueryRow(ctx, "SELECT organization_id FROM "+table+" WHERE id = $1"+suffix, subject.ID).Scan(&owner) //nolint:gosec // table is one of three literals
	return owner, wrapErr(err)
}

// judge applies model.Confine to an owner and a place, and asks the place's
// organization whether it takes external members when that is what the write
// would make. It answers the placement, or the refusal.
func judge(ctx context.Context, q rowQuerier, owner, place *uuid.UUID, instance bool) (model.Placement, error) {
	placement := model.Confine(owner, place, instance)
	switch placement {
	case model.PlacementOutOfScope:
		return placement, model.ErrPrincipalOutOfScope
	case model.PlacementExternal:
		var (
			ref   model.OrganizationRef
			allow bool
		)
		if err := q.QueryRow(ctx, "SELECT id, slug, name, allow_external_members FROM organizations WHERE id = $1", *place).
			Scan(&ref.ID, &ref.Slug, &ref.Name, &allow); err != nil {
			return placement, wrapErr(err)
		}
		if !allow {
			return placement, model.ErrExternalMembersNotAllowed.With(ref.Params())
		}
	}
	return placement, nil
}

// confine is the check every attaching write runs inside its transaction
// before it writes: the subject's row and the place's owner are read and
// locked, and the write is refused with principal_out_of_scope or
// external_members_not_allowed when it would break confinement.
func confine(ctx context.Context, tx pgx.Tx, place Place, subject model.Subject) error {
	owner, err := principalOwner(ctx, tx, subject, true)
	if err != nil {
		return err
	}
	at, err := placeOwner(ctx, tx, place, true)
	if err != nil {
		return err
	}
	_, err = judge(ctx, tx, owner, at, place.Instance)
	return err
}

// Placement answers, without writing or locking anything, how a subject would
// stand at a place: inside its scope or an external member, or the refusal a
// write would get. It is what a service asks before a write that needs
// organizations on depending on the answer — adding an external member is growth — and
// before writing something else first, such as an invitation's account. The
// write itself asks again, in its own transaction.
func (s *Store) Placement(ctx context.Context, place Place, subject model.Subject) (model.Placement, error) {
	owner, err := principalOwner(ctx, s.pool, subject, false)
	if err != nil {
		return 0, err
	}
	return s.PlacementOf(ctx, place, owner)
}

// PlacementOf is Placement for a principal that does not exist yet and will be
// owned by owner: what an invitation is checked with before its account is
// made.
func (s *Store) PlacementOf(ctx context.Context, place Place, owner *uuid.UUID) (model.Placement, error) {
	at, err := placeOwner(ctx, s.pool, place, false)
	if err != nil {
		return 0, err
	}
	return judge(ctx, s.pool, owner, at, place.Instance)
}

// confinementViolations counts the rows anywhere that break confinement. It is
// what the property test asserts is zero after any sequence of writes, and the
// one statement of the invariant in SQL: a membership held by an owned
// principal outside its organization, an owned principal in a group of another
// scope, an instance-level group holding an owned principal, and an instance
// privilege held by an owned user or group.
const confinementViolations = `SELECT
  (SELECT count(*) FROM memberships m
     LEFT JOIN users u ON u.id = m.user_id
     LEFT JOIN identities i ON i.id = m.identity_id
     LEFT JOIN groups g ON g.id = m.group_id
     LEFT JOIN projects p ON p.id = m.project_id
   WHERE COALESCE(u.organization_id, i.organization_id, g.organization_id) IS NOT NULL AND (
     (m.project_id IS NULL AND m.organization_id IS NULL)
     OR (m.organization_id IS NOT NULL AND m.organization_id <> COALESCE(u.organization_id, i.organization_id, g.organization_id))
     OR (m.project_id IS NOT NULL AND p.organization_id IS DISTINCT FROM COALESCE(u.organization_id, i.organization_id, g.organization_id))))
+ (SELECT count(*) FROM group_members gm
     JOIN groups g ON g.id = gm.group_id
     LEFT JOIN users u ON u.id = gm.user_id
     LEFT JOIN identities i ON i.id = gm.identity_id
   WHERE COALESCE(u.organization_id, i.organization_id) IS NOT NULL
     AND g.organization_id IS DISTINCT FROM COALESCE(u.organization_id, i.organization_id))
+ (SELECT count(*) FROM instance_privileges ip
     LEFT JOIN users u ON u.id = ip.user_id
     LEFT JOIN groups g ON g.id = ip.group_id
   WHERE COALESCE(u.organization_id, g.organization_id) IS NOT NULL)`

// ConfinementViolations counts the rows that break confinement, which must
// always be zero. Nothing but a test asks.
func (s *Store) ConfinementViolations(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, confinementViolations).Scan(&n)
	return n, wrapErr(err)
}
