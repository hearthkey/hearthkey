package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/apierr"
	"github.com/hearthkey/hearthkey/backend/internal/audit"
	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/license"
	"github.com/hearthkey/hearthkey/backend/internal/mail"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/store"
)

const (
	// InvitationTTL is how long an invitation link lasts.
	InvitationTTL = 72 * time.Hour
	// PasswordResetTTL is how long a password reset link lasts. It is short
	// because the link is the whole credential.
	PasswordResetTTL = time.Hour
	// DirectoryLimit caps the directory lookup, which answers anyone with a
	// user session and so says as little as it can.
	DirectoryLimit = 10
	// deletedEmailDomain is where an anonymised account's placeholder address
	// points: a reserved domain (RFC 2606) that can never take delivery.
	deletedEmailDomain = "users.invalid"
)

var (
	// ErrUserNotFound answers an unknown user id.
	ErrUserNotFound = apierr.New("user_not_found", "no such user")
	// ErrEmailTaken answers an address another account already holds.
	ErrEmailTaken = apierr.New("email_taken", "a user with that email address already exists")
	// ErrInvitationInvalid answers an invitation link that will not resolve.
	// It never says why — used, superseded, expired or never valid — and
	// never confirms that an account exists.
	ErrInvitationInvalid = apierr.New("invitation_invalid", "this invitation link is no longer valid")
	// ErrResetTokenInvalid is ErrInvitationInvalid for a password reset link,
	// and says as little.
	ErrResetTokenInvalid = apierr.New("reset_token_invalid", "this password reset link is no longer valid")
	// ErrLastAdmin refuses a change that would leave the instance, or a
	// project, with no active administrator. One code covers both: which is
	// meant is which route answered.
	ErrLastAdmin = apierr.New("last_admin", "there must be one active administrator left")
	// ErrCannotModifySelf refuses disabling or deleting your own account:
	// someone else has to do it, so nobody locks the instance out by hand.
	ErrCannotModifySelf = apierr.New("cannot_modify_self", "you cannot do this to your own account")
	// ErrUserStatusInvalid refuses an action that does not apply to a user in
	// the state they are in: resending an invitation to someone who has
	// accepted, or issuing a reset link to someone who never did. Its params
	// carry the status as "status".
	ErrUserStatusInvalid = apierr.New("user_status_invalid", "this action does not apply to a user in that state")
	// ErrFieldNotSupported refuses a field this server accepts in its shape
	// but cannot act on yet, rather than quietly dropping what was asked
	// for. Its params name the field.
	ErrFieldNotSupported = apierr.New("field_not_supported", "this field is not supported by this server yet")
)

// statusInvalid returns ErrUserStatusInvalid naming the status the user is in.
func statusInvalid(s model.UserStatus) error {
	return ErrUserStatusInvalid.With(map[string]any{"status": string(s)})
}

// fieldNotSupported returns ErrFieldNotSupported naming the field.
func fieldNotSupported(field string) error {
	return ErrFieldNotSupported.With(map[string]any{"field": field})
}

// Users is the account lifecycle: invitations, acceptance, password resets,
// disabling, enabling, deletion and the instance role. It sits beside Service
// in this package because everything it does turns on credentials and
// sessions — a reset revokes every token, a disable revokes them in the same
// transaction as the status change — and because the single-use links it
// issues must stay structurally apart from the tokens the bearer middleware
// resolves.
type Users struct {
	st    *store.Store
	auth  *Service
	audit audit.Sink
	// mail is the only way a message leaves here, and links is the only
	// place a URL comes from: neither reads a request.
	mail  *mail.Mailer
	links mail.Links
	// lic answers whether organizations may grow, which is the one licence
	// question asked here: adding an external member to a group an
	// organization owns is growth. The community answer is no.
	lic license.Features
	log *slog.Logger
	now func() time.Time
}

// NewUsers wires the lifecycle over the store, the credential service, the
// audit sink and the mailer.
func NewUsers(st *store.Store, svc *Service, sink audit.Sink, mailer *mail.Mailer, links mail.Links, log *slog.Logger) *Users {
	return &Users{st: st, auth: svc, audit: sink, mail: mailer, links: links, lic: license.Community{}, log: log, now: time.Now}
}

// UseLicense wires the licence's feature checks in place of the community
// answer.
func (u *Users) UseLicense(f license.Features) {
	if f != nil {
		u.lic = f
	}
}

// organizationsRequired is the refusal of growth while the licence does not
// let organizations grow.
func organizationsRequired() error {
	return license.ErrRequired.With(map[string]any{"feature": license.FeatureOrganizations})
}

// owner is the organization that owns a person, the zero id for an
// instance-level one, which is how an audit event names it.
func owner(u model.User) uuid.UUID {
	if u.OrganizationID == nil {
		return uuid.Nil
	}
	return *u.OrganizationID
}

// UserDetails is a user as the administrative routes see them: the row, the
// instance role their membership carries, and when an outstanding invitation
// runs out.
type UserDetails struct {
	model.UserWithRole
	// CanCreateProjects is the resolved answer to whether this person may
	// create a project: their instance role, or a grant of theirs that is in
	// force. It is resolved here so that no client evaluates the rule itself.
	CanCreateProjects bool
	// CanCreateIdentities is the same answer for making machine identities.
	CanCreateIdentities bool
	// TOTP says whether they have a confirmed authenticator and Passkeys how
	// many credentials they registered, which is what an administrator's list
	// shows as their second factors. Neither says anything about the factor
	// itself, only that one exists.
	TOTP     bool
	Passkeys int
	// Groups are the groups they are in, in slug order. What each group
	// reaches is the group's own business; this only says who is in what.
	Groups []model.Group
	// Organization names the organization that owns them, nil for an
	// instance-level person.
	Organization *model.OrganizationRef
}

func details(row model.UserWithRole) UserDetails {
	return UserDetails{UserWithRole: row}
}

// OrganizationUserDetails is one of an organization's people as its routes
// serve them: a person it owns or an external member, with what they may
// create answered in that organization.
type OrganizationUserDetails struct {
	UserDetails
	External bool
}

// resolved is details with canCreateProjects filled in for a whole page of
// people: the grants in force are read in one query rather than one per
// person, and the verdict is authz's either way. For a person an
// organization owns the answers are that organization's, since that is where
// they create things; for anybody else the instance's.
func (u *Users) resolved(ctx context.Context, rows []model.UserWithRole) ([]UserDetails, error) {
	return u.resolvedIn(ctx, rows, nil)
}

// resolvedIn is resolved, with the answers given in one organization for
// everybody when in is set: what an organization's people listing shows.
func (u *Users) resolvedIn(ctx context.Context, rows []model.UserWithRole, in *uuid.UUID) ([]UserDetails, error) {
	ids := make([]uuid.UUID, 0, len(rows))
	owners := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
		if row.OrganizationID != nil {
			owners = append(owners, *row.OrganizationID)
		}
	}
	live, err := u.st.LiveInstancePermissions(ctx, ids, u.now())
	if err != nil {
		return nil, fmt.Errorf("live instance privileges: %w", err)
	}
	refs, err := u.st.OrganizationRefs(ctx, owners)
	if err != nil {
		return nil, fmt.Errorf("organization refs: %w", err)
	}
	inOrganization, err := u.st.OrganizationStandingsOfUsers(ctx, ids, in, u.now())
	if err != nil {
		return nil, fmt.Errorf("organization standings: %w", err)
	}
	// The second factors and the groups are read for the page in one query
	// each too, for the same reason: a listing must not cost one query per
	// person.
	totp, err := u.st.ConfirmedTOTPFor(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("confirmed authenticators: %w", err)
	}
	passkeys, err := u.st.CountPasskeysFor(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("count passkeys: %w", err)
	}
	groups, err := u.st.GroupsOfUsers(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("groups of users: %w", err)
	}
	list := make([]UserDetails, 0, len(rows))
	for _, row := range rows {
		d := details(row)
		if row.OrganizationID != nil {
			if ref, ok := refs[*row.OrganizationID]; ok {
				d.Organization = &ref
			}
		}
		if in != nil || row.OrganizationID != nil {
			res := authz.OrganizationResolutionOf(inOrganization[row.ID])
			d.CanCreateProjects = res.Allowed(authz.SubjectProject, authz.ActionCreate)
			d.CanCreateIdentities = res.Allowed(authz.SubjectIdentity, authz.ActionCreate)
		} else {
			docs, err := documents(live[row.ID])
			if err != nil {
				return nil, err
			}
			d.CanCreateProjects = authz.GrantsProjectCreation(authz.InstanceRole(d.InstanceRole), docs)
			d.CanCreateIdentities = authz.GrantsIdentityCreation(authz.InstanceRole(d.InstanceRole), docs)
		}
		d.TOTP = totp[row.ID]
		d.Passkeys = passkeys[row.ID]
		d.Groups = groups[row.ID]
		list = append(list, d)
	}
	return list, nil
}

// Link is a single-use link handed to whoever asked for it, and whether a
// message carrying it really left through SMTP. MailSent false is never an
// error: the link in the same answer is the fallback, and on an install with
// no relay it is the only path.
type Link struct {
	URL       string
	ExpiresAt time.Time
	MailSent  bool
}

// Invitation is what the invitation page may learn from a link: who invited
// whom, and until when. It says nothing else about the account.
type Invitation struct {
	Email         string
	InvitedByName string
	ExpiresAt     time.Time
	// Organization is the organization the account will belong to, nil for
	// an instance-level one.
	Organization *model.OrganizationRef
}

// InviteInput is a request to invite someone.
type InviteInput struct {
	Email string
	// InstanceRole is admin or member; empty means member. It is for an
	// instance-level person only.
	InstanceRole string
	// Organization, when set, is the organization that will own the person,
	// and OrganizationRole the role their home membership of it carries
	// (admin, member or no-access; empty means member). They get no instance
	// membership. The caller has settled that the inviter may do this.
	Organization     *model.OrganizationRef
	OrganizationRole string
	// Groups are the groups to put them in at once, by id, so that somebody
	// can be given a team's access before they have ever signed in. The
	// projects an invitation names are memberships, and are written by whoever
	// owns them once the account exists; this package does not know what a
	// project is.
	Groups []string
	// SendMail nil means yes, which is what a client that omits it expects.
	SendMail *bool
}

// UserPatch changes a user. A nil field is left alone.
type UserPatch struct {
	InstanceRole *string
	Status       *string
	FirstName    *string
	LastName     *string
	Email        *string
}

// Get returns one user with their instance role.
func (u *Users) Get(ctx context.Context, id uuid.UUID) (UserDetails, error) {
	row, err := u.st.GetUserWithRole(ctx, id, u.now())
	switch {
	case errors.Is(err, store.ErrNotFound):
		return UserDetails{}, ErrUserNotFound
	case err != nil:
		return UserDetails{}, fmt.Errorf("get user: %w", err)
	}
	list, err := u.resolved(ctx, []model.UserWithRole{row})
	if err != nil {
		return UserDetails{}, err
	}
	return list[0], nil
}

// List returns one page of users in email order, the cursor for the page
// after it and how many users the filter selects.
func (u *Users) List(ctx context.Context, f store.UserFilter, page httpx.Page) (httpx.Listing[UserDetails], error) {
	if f.Status != "" && !f.Status.Valid() {
		return httpx.Listing[UserDetails]{}, statusInvalid(f.Status)
	}
	if f.Role != "" && !authz.InstanceRole(f.Role).Valid() {
		return httpx.Listing[UserDetails]{}, authz.ErrRoleNotFound
	}
	got, err := u.st.ListUsers(ctx, f, store.PageAt(page.After, page.Limit), u.now())
	if err != nil {
		return httpx.Listing[UserDetails]{}, fmt.Errorf("list users: %w", err)
	}
	l := httpx.PageOf(got.Rows, got.Total, got.Offset, got.Before, page, store.UserCursorKey)
	list, err := u.resolved(ctx, l.Rows)
	if err != nil {
		return httpx.Listing[UserDetails]{}, err
	}
	return httpx.ListingOf(l, list), nil
}

// ListOrganization returns one page of an organization's people — the ones it
// owns, then its external members, each by name — with what each may create
// answered in that organization.
func (u *Users) ListOrganization(ctx context.Context, org uuid.UUID, f store.OrganizationUserFilter, page httpx.Page) (httpx.Listing[OrganizationUserDetails], error) {
	if f.Status != "" && !f.Status.Valid() {
		return httpx.Listing[OrganizationUserDetails]{}, statusInvalid(f.Status)
	}
	got, err := u.st.ListOrganizationUsers(ctx, org, f, store.PageAt(page.After, page.Limit), u.now())
	if err != nil {
		return httpx.Listing[OrganizationUserDetails]{}, fmt.Errorf("list organization users: %w", err)
	}
	l := httpx.PageOf(got.Rows, got.Total, got.Offset, got.Before, page, store.OrganizationUserCursorKey)
	list, err := u.organizationDetails(ctx, org, l.Rows)
	if err != nil {
		return httpx.Listing[OrganizationUserDetails]{}, err
	}
	return httpx.ListingOf(l, list), nil
}

// GetInOrganization returns one of an organization's people: a person it owns
// or one of its external members. Anybody else is user_not_found, as a person
// who does not exist is.
func (u *Users) GetInOrganization(ctx context.Context, org, id uuid.UUID) (OrganizationUserDetails, error) {
	row, err := u.st.GetOrganizationUser(ctx, org, id, u.now())
	switch {
	case errors.Is(err, store.ErrNotFound):
		return OrganizationUserDetails{}, ErrUserNotFound
	case err != nil:
		return OrganizationUserDetails{}, fmt.Errorf("get organization user: %w", err)
	}
	list, err := u.organizationDetails(ctx, org, []store.OrganizationUser{row})
	if err != nil {
		return OrganizationUserDetails{}, err
	}
	return list[0], nil
}

// organizationDetails resolves a page of an organization's people in that
// organization, keeping of their groups only the ones it owns: an external
// member's other groups are not its business.
func (u *Users) organizationDetails(ctx context.Context, org uuid.UUID, rows []store.OrganizationUser) ([]OrganizationUserDetails, error) {
	plain := make([]model.UserWithRole, 0, len(rows))
	for _, r := range rows {
		plain = append(plain, r.UserWithRole)
	}
	resolved, err := u.resolvedIn(ctx, plain, &org)
	if err != nil {
		return nil, err
	}
	out := make([]OrganizationUserDetails, 0, len(rows))
	for i, r := range rows {
		d := resolved[i]
		groups := make([]model.Group, 0, len(d.Groups))
		for _, g := range d.Groups {
			if g.OrganizationID != nil && *g.OrganizationID == org {
				groups = append(groups, g)
			}
		}
		d.Groups = groups
		out = append(out, OrganizationUserDetails{UserDetails: d, External: r.External})
	}
	return out, nil
}

// Directory answers "who is this person" for a caller who needs to find
// someone without being an administrator: a name prefix or an exact address,
// at most DirectoryLimit matches, never a partial address. Who they may find
// is scoped: an instance administrator (everyone) anybody; a person an
// organization owns its people and external members; anybody else the
// instance-level people and those of the organizations they belong to.
func (u *Users) Directory(ctx context.Context, c Caller, query string, everyone bool) ([]UserDetails, error) {
	if query == "" {
		return []UserDetails{}, nil
	}
	scope := store.DirectoryScope{Everyone: everyone, Viewer: c.Principal}
	if c.User != nil {
		scope.Organization = c.User.OrganizationID
	}
	rows, err := u.st.SearchUsers(ctx, query, DirectoryLimit, u.now(), scope)
	if err != nil {
		return nil, fmt.Errorf("search users: %w", err)
	}
	list := make([]UserDetails, 0, len(rows))
	for _, row := range rows {
		list = append(list, details(row))
	}
	return list, nil
}

// InstanceRole is the role a user holds on the instance, or "" when they hold
// none. It is what the instance permission check asks.
func (u *Users) InstanceRole(ctx context.Context, id uuid.UUID) (authz.InstanceRole, error) {
	role, err := u.st.InstanceRole(ctx, id, u.now())
	if err != nil {
		return "", fmt.Errorf("instance role: %w", err)
	}
	return authz.InstanceRole(role), nil
}

// Invite creates an invited user and the link that lets them accept. The row
// exists before the person ever signs in, so access can be given to it, and
// the link is returned to the administrator whether or not a message went
// out: with no relay configured, showing it once is the only path.
func (u *Users) Invite(ctx context.Context, c Caller, in InviteInput) (UserDetails, Link, error) {
	if c.User == nil {
		return UserDetails{}, Link{}, ErrForbidden
	}
	email, err := NormalizeEmail(in.Email)
	if err != nil {
		return UserDetails{}, Link{}, err
	}
	var home *uuid.UUID
	role := string(authz.InstanceMember)
	if in.Organization != nil {
		home = &in.Organization.ID
		role = string(authz.OrgRoleMember)
		if in.OrganizationRole != "" {
			if _, ok := authz.BuiltInOrganizationRole(authz.RoleSlug(in.OrganizationRole)); !ok {
				return UserDetails{}, Link{}, authz.ErrRoleNotFound
			}
			role = in.OrganizationRole
		}
	} else if in.InstanceRole != "" {
		if !authz.InstanceRole(in.InstanceRole).Valid() {
			return UserDetails{}, Link{}, authz.ErrRoleNotFound
		}
		role = in.InstanceRole
	}
	// The groups are read before the account is made, and each asked whether
	// the new person may sit in it, so a request naming one that is not there
	// or one they may not join leaves nothing behind.
	groups, err := u.resolveGroups(ctx, in.Groups, home)
	if err != nil {
		return UserDetails{}, Link{}, err
	}

	var user model.User
	if home != nil {
		user, err = u.st.CreateOwnedUser(ctx, email, *home, role, c.User.ID)
	} else {
		user, err = u.st.CreateInvitedUser(ctx, email, role, c.User.ID)
	}
	switch {
	case errors.Is(err, store.ErrConflict):
		return UserDetails{}, Link{}, ErrEmailTaken
	case err != nil:
		return UserDetails{}, Link{}, fmt.Errorf("create user: %w", err)
	}
	u.record(ctx, c, audit.UserInvited, user)
	if home != nil {
		// The home membership was written with the account, and is recorded
		// as the membership routes record one.
		u.audit.Record(ctx, audit.Event{
			Action: audit.MembershipCreated, Actor: c.Principal, ActorName: c.Name(),
			Target: &model.Principal{Type: model.PrincipalUser, ID: user.ID}, OrganizationID: *home, Role: role, At: u.now(),
		})
	}
	if err := u.attachGroups(ctx, c, user, groups); err != nil {
		return UserDetails{}, Link{}, err
	}

	link, err := u.invitationLink(ctx, c, user, in.SendMail)
	if err != nil {
		return UserDetails{}, Link{}, err
	}
	u.log.Info("user invited", "user", user.ID, "by", c.User.ID, "role", role, "organization", home, "mail_sent", link.MailSent)
	// Their own row holds no grant yet, so their instance role and whatever
	// the groups they were put in carry is the whole answer to what they may
	// do; Get resolves both from the database rather than guessing here.
	details, err := u.Get(ctx, user.ID)
	if err != nil {
		return UserDetails{}, Link{}, err
	}
	details.InviteExpiresAt = &link.ExpiresAt
	return details, link, nil
}

// ResendInvite issues a new invitation link, which voids the one it replaces.
// It applies only to someone who has not accepted yet.
func (u *Users) ResendInvite(ctx context.Context, c Caller, id uuid.UUID, sendMail *bool) (Link, error) {
	if c.User == nil {
		return Link{}, ErrForbidden
	}
	user, err := u.user(ctx, id)
	if err != nil {
		return Link{}, err
	}
	if user.Status != model.UserInvited {
		return Link{}, statusInvalid(user.Status)
	}
	link, err := u.invitationLink(ctx, c, user, sendMail)
	if err != nil {
		return Link{}, err
	}
	u.record(ctx, c, audit.UserInvited, user)
	u.log.Info("invitation resent", "user", user.ID, "by", c.User.ID, "mail_sent", link.MailSent)
	return link, nil
}

// SendInvitation issues the invitation link of a person invited outside this
// type's own Invite — an organization's first administrator, made with the
// organization — and, unless sendMail says otherwise, mails it.
func (u *Users) SendInvitation(ctx context.Context, c Caller, user model.User, sendMail *bool) (Link, error) {
	if c.User == nil {
		return Link{}, ErrForbidden
	}
	link, err := u.invitationLink(ctx, c, user, sendMail)
	if err != nil {
		return Link{}, err
	}
	u.record(ctx, c, audit.UserInvited, user)
	return link, nil
}

// invitationLink issues the token, builds the link and, unless the request
// asked otherwise, mails it. The message names the organization that owns the
// account, when one does.
func (u *Users) invitationLink(ctx context.Context, c Caller, user model.User, sendMail *bool) (Link, error) {
	token, expires, err := u.issueToken(ctx, user.ID, model.PurposeInvite, InvitationTTL, &c.Principal.ID)
	if err != nil {
		return Link{}, err
	}
	org, err := u.ownerRef(ctx, user)
	if err != nil {
		return Link{}, err
	}
	link := Link{URL: u.links.Invitation(token), ExpiresAt: expires}
	if sendMail == nil || *sendMail {
		params := mail.InvitationParams{InviterName: c.Name(), Link: link.URL, ExpiresAt: expires}
		if org != nil {
			params.Organization = org.Name
		}
		link.MailSent = u.mail.Send(ctx, mail.Recipient{Address: user.Email, UserID: user.ID}, params)
	}
	return link, nil
}

// ownerRef names the organization that owns a person, nil for an
// instance-level one.
func (u *Users) ownerRef(ctx context.Context, user model.User) (*model.OrganizationRef, error) {
	return u.OrganizationRef(ctx, user.OrganizationID)
}

// OrganizationRef names the organization with this id, deleted or not; nil
// for a nil id, which is what an instance-level principal's owner is.
func (u *Users) OrganizationRef(ctx context.Context, id *uuid.UUID) (*model.OrganizationRef, error) {
	if id == nil {
		return nil, nil
	}
	refs, err := u.st.OrganizationRefs(ctx, []uuid.UUID{*id})
	if err != nil {
		return nil, fmt.Errorf("organization refs: %w", err)
	}
	if ref, ok := refs[*id]; ok {
		return &ref, nil
	}
	return nil, nil
}

// Invitation describes a link to whoever opens it: the address it was sent
// to, who invited them and when it expires. Every reason a link will not
// resolve answers the same error.
func (u *Users) Invitation(ctx context.Context, token string) (Invitation, error) {
	row, err := u.liveToken(ctx, token, model.PurposeInvite, ErrInvitationInvalid)
	if err != nil {
		return Invitation{}, err
	}
	user, err := u.st.GetUser(ctx, row.UserID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Invitation{}, ErrInvitationInvalid
	case err != nil:
		return Invitation{}, fmt.Errorf("get user: %w", err)
	case user.Status != model.UserInvited:
		return Invitation{}, ErrInvitationInvalid
	}
	inv := Invitation{Email: user.Email, ExpiresAt: row.ExpiresAt}
	if inv.Organization, err = u.ownerRef(ctx, user); err != nil {
		return Invitation{}, err
	}
	if row.CreatedBy != nil {
		if inviter, err := u.st.GetUser(ctx, *row.CreatedBy); err == nil {
			inv.InvitedByName = inviter.Name()
		}
	}
	return inv, nil
}

// Accept turns an invitation into an account: the names, a first password
// under the usual policy, and a session. The address was fixed by the
// invitation, so it is verified by the fact that the link arrived. The
// session records o, as every login path does.
//
// It answers a login result, because the instance policy applies to the new
// account like any other: somebody it covers is asked to set a factor up
// before there is a session, exactly as at the password step.
func (u *Users) Accept(ctx context.Context, token, firstName, lastName, password string, o Origin) (LoginResult, error) {
	firstName, err := model.NormalizeFirstName(firstName)
	if err != nil {
		return LoginResult{}, err
	}
	lastName, err = model.NormalizeLastName(lastName)
	if err != nil {
		return LoginResult{}, err
	}
	if err := ValidatePassword(password); err != nil {
		return LoginResult{}, err
	}
	// A link that will not resolve is refused before any hashing, so guessing
	// tokens cannot spend the server's Argon2 budget; the link is spent after
	// it, so a request that fails on the way leaves the invitation usable.
	if _, err := u.liveToken(ctx, token, model.PurposeInvite, ErrInvitationInvalid); err != nil {
		return LoginResult{}, err
	}
	hash, err := u.auth.hashPassword(ctx, password)
	if err != nil {
		return LoginResult{}, err
	}

	now := u.now()
	row, err := u.st.ConsumeActionToken(ctx, HashToken(token), model.PurposeInvite, now)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return LoginResult{}, ErrInvitationInvalid
	case err != nil:
		return LoginResult{}, fmt.Errorf("consume invitation: %w", err)
	}
	user, err := u.st.ActivateUser(ctx, row.UserID, firstName, lastName, hash, now)
	switch {
	case errors.Is(err, store.ErrNotFound):
		// The row is no longer invited: disabled, deleted or already
		// accepted. The link says nothing about which.
		return LoginResult{}, ErrInvitationInvalid
	case err != nil:
		return LoginResult{}, fmt.Errorf("activate user: %w", err)
	}
	u.audit.Record(ctx, audit.Event{
		Action: audit.UserInvitationAccepted,
		Actor:  model.Principal{Type: model.PrincipalUser, ID: user.ID}, ActorName: user.Name(),
		Target: &model.Principal{Type: model.PrincipalUser, ID: user.ID}, OrganizationID: owner(user), At: now,
	})
	u.log.Info("invitation accepted", "user", user.ID)

	required, err := u.auth.mfaRequiredFor(ctx, user.ID)
	if err != nil {
		return LoginResult{}, err
	}
	if required {
		return u.auth.enrolment(ctx, user, o.Addr)
	}
	sess, err := u.auth.issue(ctx, model.Principal{Type: model.PrincipalUser, ID: user.ID}, model.TokenBrowser, o, SessionTTL)
	if err != nil {
		return LoginResult{}, err
	}
	return LoginResult{User: user, Session: sess}, nil
}

// IssueResetLink is an administrator asking for a password reset on someone
// else's account. It revokes their sessions first — whoever needs the reset
// cannot be relied on to still control the account — and never sets a
// password on their behalf.
func (u *Users) IssueResetLink(ctx context.Context, c Caller, id uuid.UUID, sendMail *bool) (Link, error) {
	if c.User == nil {
		return Link{}, ErrForbidden
	}
	user, err := u.user(ctx, id)
	if err != nil {
		return Link{}, err
	}
	if user.Status == model.UserInvited {
		// There is no password to reset yet; the invitation is the link that
		// applies, and :resend-invite is how to reissue it.
		return Link{}, statusInvalid(user.Status)
	}
	link, err := u.resetLink(ctx, user, &c.Principal.ID, sendMail)
	if err != nil {
		return Link{}, err
	}
	u.record(ctx, c, audit.UserPasswordResetIssued, user)
	u.log.Info("password reset issued", "user", user.ID, "by", c.User.ID, "mail_sent", link.MailSent)
	return link, nil
}

// ResetLinkFor is the server binary's own reset path, for an operator who
// can reach the database but cannot sign in. It has no caller and mails
// nothing: it prints the link and revokes the sessions, and records who it
// was for with the server itself as the actor.
func (u *Users) ResetLinkFor(ctx context.Context, email string) (model.User, Link, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		return model.User{}, Link{}, err
	}
	user, err := u.st.GetUserByEmail(ctx, email)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return model.User{}, Link{}, ErrUserNotFound
	case err != nil:
		return model.User{}, Link{}, fmt.Errorf("get user: %w", err)
	}
	no := false
	link, err := u.resetLink(ctx, user, nil, &no)
	if err != nil {
		return model.User{}, Link{}, err
	}
	u.audit.Record(ctx, audit.Event{
		Action: audit.UserPasswordResetIssued,
		Actor:  model.Principal{Type: audit.ActorServerCLI}, ActorName: string(audit.ActorServerCLI),
		Target: &model.Principal{Type: model.PrincipalUser, ID: user.ID}, OrganizationID: owner(user), At: u.now(),
	})
	return user, link, nil
}

// resetLink revokes the user's sessions, issues a reset token and, unless
// the caller asked otherwise, mails it.
func (u *Users) resetLink(ctx context.Context, user model.User, by *uuid.UUID, sendMail *bool) (Link, error) {
	// Their half-finished sign-ins go with the sessions: whoever needs the
	// reset cannot be relied on to still control the account.
	if _, err := u.st.RevokeUserSessions(ctx, user.ID, u.now()); err != nil {
		return Link{}, fmt.Errorf("revoke sessions: %w", err)
	}
	token, expires, err := u.issueToken(ctx, user.ID, model.PurposePasswordReset, PasswordResetTTL, by)
	if err != nil {
		return Link{}, err
	}
	link := Link{URL: u.links.PasswordReset(token), ExpiresAt: expires}
	if sendMail == nil || *sendMail {
		link.MailSent = u.mail.Send(ctx, mail.Recipient{Address: user.Email, UserID: user.ID},
			mail.PasswordResetParams{Link: link.URL, ExpiresAt: expires})
	}
	return link, nil
}

// Forgot is the self-service path. It answers the same way and does the same
// work whatever the address is, so it says nothing about who has an account,
// and it sends through the detached mailer so the answer never waits on a
// relay. A message goes out only to an active user, and only where mail is
// configured; with no relay the route is a no-op and the login page says to
// ask an administrator instead.
func (u *Users) Forgot(ctx context.Context, email, addr string) error {
	// The same per-address budget the login route uses. Asking counts
	// against it whether or not anything is sent, so the route cannot be
	// used to probe addresses in bulk either.
	now := u.now()
	if blocked, wait := u.auth.addrLimiter.blocked(addr, now); blocked {
		return &RateLimitedError{RetryAfter: wait}
	}
	u.auth.addrLimiter.fail(addr, now)

	normalized, err := NormalizeEmail(email)
	if err != nil {
		return nil
	}
	user, err := u.st.GetUserByEmail(ctx, normalized)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return nil
	case err != nil:
		return fmt.Errorf("look up user: %w", err)
	case !user.CanSignIn() || !u.mail.Configured():
		return nil
	}
	token, expires, err := u.issueToken(ctx, user.ID, model.PurposePasswordReset, PasswordResetTTL, nil)
	if err != nil {
		return err
	}
	u.mail.SendDetached(mail.Recipient{Address: user.Email, UserID: user.ID},
		mail.PasswordResetParams{Link: u.links.PasswordReset(token), ExpiresAt: expires})
	u.audit.Record(ctx, audit.Event{
		Action: audit.UserPasswordResetIssued,
		Actor:  model.Principal{Type: model.PrincipalUser, ID: user.ID}, ActorName: user.Name(),
		Target: &model.Principal{Type: model.PrincipalUser, ID: user.ID}, OrganizationID: owner(user), At: now,
	})
	return nil
}

// ResetPassword spends a reset link: it sets the password, revokes every
// session the user had, and tells the address that its password changed.
// Setting the password deletes the user's reset link, the spent one included,
// so none is left behind that another request could race for.
func (u *Users) ResetPassword(ctx context.Context, token, password string) error {
	if err := ValidatePassword(password); err != nil {
		return err
	}
	// As in Accept: resolve the link before hashing, spend it after.
	if _, err := u.liveToken(ctx, token, model.PurposePasswordReset, ErrResetTokenInvalid); err != nil {
		return err
	}
	hash, err := u.auth.hashPassword(ctx, password)
	if err != nil {
		return err
	}
	now := u.now()
	row, err := u.st.ConsumeActionToken(ctx, HashToken(token), model.PurposePasswordReset, now)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return ErrResetTokenInvalid
	case err != nil:
		return fmt.Errorf("consume reset token: %w", err)
	}
	user, err := u.st.GetUser(ctx, row.UserID)
	if err != nil {
		return fmt.Errorf("get user: %w", err)
	}
	if err := u.st.UpdateUserPassword(ctx, user.ID, hash, now); err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	principal := model.Principal{Type: model.PrincipalUser, ID: user.ID}
	revoked, err := u.st.RevokeUserSessions(ctx, user.ID, now)
	if err != nil {
		return fmt.Errorf("revoke sessions: %w", err)
	}
	u.audit.Record(ctx, audit.Event{
		Action: audit.AccountPasswordReset, Actor: principal, ActorName: user.Name(),
		Target: &principal, OrganizationID: owner(user), At: now,
	})
	u.mail.Send(ctx, mail.Recipient{Address: user.Email, UserID: user.ID}, mail.PasswordChangedParams{})
	u.log.Info("password reset", "user", user.ID, "sessions_revoked", revoked)
	return nil
}

// Patch changes a user's instance role, status, names or address. Each part
// is applied only if the request names it, and each records its own event.
func (u *Users) Patch(ctx context.Context, c Caller, id uuid.UUID, in UserPatch) (UserDetails, error) {
	if c.User == nil {
		return UserDetails{}, ErrForbidden
	}
	user, err := u.user(ctx, id)
	if err != nil {
		return UserDetails{}, err
	}
	// Everything is checked before anything is written, so a patch that is
	// going to be refused changes nothing at all.
	patch, err := profilePatch(in)
	if err != nil {
		return UserDetails{}, err
	}
	var role authz.InstanceRole
	if in.InstanceRole != nil {
		role = authz.InstanceRole(*in.InstanceRole)
		if !role.Valid() {
			return UserDetails{}, authz.ErrRoleNotFound
		}
		// A person an organization owns holds nothing on the instance. The
		// store refuses the write too; asking here refuses the whole patch
		// before any of it is written.
		if user.OrganizationID != nil {
			return UserDetails{}, model.ErrPrincipalOutOfScope
		}
	}
	var status model.UserStatus
	if in.Status != nil {
		// Invited is where the lifecycle starts, not somewhere to be put.
		if status = model.UserStatus(*in.Status); status != model.UserActive && status != model.UserDisabled {
			return UserDetails{}, statusInvalid(status)
		}
		if status == model.UserDisabled && user.ID == c.Principal.ID {
			return UserDetails{}, ErrCannotModifySelf
		}
	}
	// Taking the administrator role away, by demotion or by disabling, has to
	// leave one behind.
	if (role != "" && role != authz.InstanceAdmin) || status == model.UserDisabled {
		last, err := u.isLastAdmin(ctx, user.ID)
		if err != nil {
			return UserDetails{}, err
		}
		if last {
			return UserDetails{}, ErrLastAdmin
		}
	}
	// Disabling the last administrator of an organization leaves it with
	// nobody to run it, as it would the instance.
	if status == model.UserDisabled {
		if err := u.refuseLastOrganizationAdmin(ctx, user.ID); err != nil {
			return UserDetails{}, err
		}
	}

	if patch != (store.UserPatch{}) {
		if err := u.updateProfile(ctx, c, user, patch); err != nil {
			return UserDetails{}, err
		}
	}
	if role != "" {
		if err := u.st.SetInstanceRole(ctx, user.ID, string(role)); err != nil {
			return UserDetails{}, fmt.Errorf("set instance role: %w", err)
		}
		u.record(ctx, c, audit.UserRoleUpdated, user)
		u.log.Info("instance role changed", "user", user.ID, "role", role, "by", c.Principal.ID)
	}
	if status != "" {
		if err := u.setStatus(ctx, c, user, status); err != nil {
			return UserDetails{}, err
		}
	}
	return u.Get(ctx, id)
}

// profilePatch normalises the names and the address an administrator may
// change on someone else's account. Changing the address is how an install
// with no mail moves a person to a new one, since they cannot confirm it
// themselves.
func profilePatch(in UserPatch) (store.UserPatch, error) {
	patch := store.UserPatch{}
	if in.FirstName != nil {
		name, err := model.NormalizeFirstName(*in.FirstName)
		if err != nil {
			return patch, err
		}
		patch.FirstName = &name
	}
	if in.LastName != nil {
		name, err := model.NormalizeLastName(*in.LastName)
		if err != nil {
			return patch, err
		}
		patch.LastName = &name
	}
	if in.Email != nil {
		email, err := NormalizeEmail(*in.Email)
		if err != nil {
			return patch, err
		}
		patch.Email = &email
	}
	return patch, nil
}

// updateProfile writes an already-validated profile patch.
func (u *Users) updateProfile(ctx context.Context, c Caller, user model.User, patch store.UserPatch) error {
	_, err := u.st.UpdateUser(ctx, user.ID, patch)
	switch {
	case errors.Is(err, store.ErrConflict):
		return ErrEmailTaken
	case errors.Is(err, store.ErrNotFound):
		return ErrUserNotFound
	case err != nil:
		return fmt.Errorf("update user: %w", err)
	}
	u.record(ctx, c, audit.AccountProfileUpdated, user)
	return nil
}

// setStatus disables or enables an account, its guards already checked.
// Disabling revokes everything the person holds in one transaction; enabling
// puts them back as they were.
func (u *Users) setStatus(ctx context.Context, c Caller, user model.User, status model.UserStatus) error {
	if status == model.UserDisabled {
		if _, err := u.st.DisableUser(ctx, user.ID, u.now()); err != nil {
			return fmt.Errorf("disable user: %w", err)
		}
		u.record(ctx, c, audit.UserDisabled, user)
		u.log.Info("user disabled", "user", user.ID, "by", c.Principal.ID)
		return nil
	}
	if _, err := u.st.EnableUser(ctx, user.ID); err != nil {
		return fmt.Errorf("enable user: %w", err)
	}
	u.record(ctx, c, audit.UserEnabled, user)
	u.log.Info("user enabled", "user", user.ID, "by", c.Principal.ID)
	return nil
}

// Delete anonymises a person in place: the row stays, because secret
// versions and audit lines point at it, and everything identifying goes.
// confirm must repeat the address, so the destructive one is never a
// mis-click. It is refused for your own account and for the last
// administrator.
func (u *Users) Delete(ctx context.Context, c Caller, id uuid.UUID, confirm string) error {
	if c.User == nil {
		return ErrForbidden
	}
	user, err := u.user(ctx, id)
	if err != nil {
		return err
	}
	if confirm != user.Email {
		return model.ErrConfirmationMismatch
	}
	if user.ID == c.Principal.ID {
		return ErrCannotModifySelf
	}
	if last, err := u.isLastAdmin(ctx, user.ID); err != nil {
		return err
	} else if last {
		return ErrLastAdmin
	}
	if err := u.refuseLastOrganizationAdmin(ctx, user.ID); err != nil {
		return err
	}
	placeholder := "deleted-" + user.ID.String() + "@" + deletedEmailDomain
	switch err := u.st.AnonymiseUser(ctx, user.ID, placeholder, u.now()); {
	case errors.Is(err, store.ErrNotFound):
		return ErrUserNotFound
	case err != nil:
		return fmt.Errorf("delete user: %w", err)
	}
	u.record(ctx, c, audit.UserDeleted, user)
	u.log.Info("user deleted", "user", user.ID, "by", c.Principal.ID)
	return nil
}

// isLastAdmin reports whether taking the administrator role away from this
// user would leave the instance with no active administrator.
func (u *Users) isLastAdmin(ctx context.Context, id uuid.UUID) (bool, error) {
	// The role they hold themselves, not one a group hands them: a group's
	// role can be taken away by changing the group, so the administrator the
	// instance is kept by has to be somebody who holds it in their own right.
	role, err := u.st.OwnInstanceRole(ctx, id, u.now())
	if err != nil {
		return false, fmt.Errorf("instance role: %w", err)
	}
	if authz.InstanceRole(role) != authz.InstanceAdmin {
		return false, nil
	}
	others, err := u.st.CountActiveUsersWithInstanceRole(ctx, string(authz.InstanceAdmin), id, u.now())
	if err != nil {
		return false, fmt.Errorf("count admins: %w", err)
	}
	return others == 0, nil
}

// refuseLastOrganizationAdmin answers last_admin when taking this person away
// would leave an organization with no permanent administrator who is an active
// person: the organization half of the guard isLastAdmin is for the instance.
func (u *Users) refuseLastOrganizationAdmin(ctx context.Context, id uuid.UUID) error {
	orgs, err := u.st.OrganizationsLastAdminOf(ctx, id, string(authz.OrgRoleAdmin))
	if err != nil {
		return fmt.Errorf("organization administrators: %w", err)
	}
	if len(orgs) > 0 {
		return ErrLastAdmin
	}
	return nil
}

// user loads a row or answers ErrUserNotFound.
func (u *Users) user(ctx context.Context, id uuid.UUID) (model.User, error) {
	user, err := u.st.GetUser(ctx, id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return model.User{}, ErrUserNotFound
	case err != nil:
		return model.User{}, fmt.Errorf("get user: %w", err)
	}
	return user, nil
}

// issueToken makes a single-use token for a purpose and stores its hash,
// voiding whatever token the user held for the same purpose.
func (u *Users) issueToken(ctx context.Context, userID uuid.UUID, purpose model.UserActionPurpose, ttl time.Duration, by *uuid.UUID) (string, time.Time, error) {
	token, hash, err := NewActionToken(purpose)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("generate token: %w", err)
	}
	expires := u.now().Add(ttl)
	if _, err := u.st.IssueActionToken(ctx, store.NewActionToken{
		UserID: userID, Purpose: purpose, TokenHash: hash, ExpiresAt: expires, CreatedBy: by,
	}); err != nil {
		return "", time.Time{}, fmt.Errorf("store token: %w", err)
	}
	return token, expires, nil
}

// liveToken resolves a presented link without spending it. Every reason it
// will not resolve answers invalid, so nothing is learned from which.
func (u *Users) liveToken(ctx context.Context, token string, purpose model.UserActionPurpose, invalid error) (model.UserActionToken, error) {
	if got, ok := ActionTokenPurpose(token); !ok || got != purpose {
		return model.UserActionToken{}, invalid
	}
	row, err := u.st.GetLiveActionToken(ctx, HashToken(token), purpose, u.now())
	switch {
	case errors.Is(err, store.ErrNotFound):
		return model.UserActionToken{}, invalid
	case err != nil:
		return model.UserActionToken{}, fmt.Errorf("get action token: %w", err)
	}
	return row, nil
}

// record reports one change about a person: who did it and, as the target,
// who it was about, by id, with the organization that owns them. Never an
// address.
func (u *Users) record(ctx context.Context, c Caller, action string, target model.User) {
	u.audit.Record(ctx, audit.Event{
		Action: action, Actor: c.Principal, ActorName: c.Name(),
		Target: &model.Principal{Type: model.PrincipalUser, ID: target.ID}, OrganizationID: owner(target), At: u.now(),
	})
}
