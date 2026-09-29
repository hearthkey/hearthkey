package projects

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/audit"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

// An additional privilege is a rule list on one membership rather than on a
// role: "this identity may also read /shared/TZ". It exists so that a one-off
// grant needs no one-off role, and it is what a no-access membership carries.
// The lifecycle is here beside the memberships it hangs off; what the rules
// mean stays internal/authz's.

var (
	// ErrPrivilegeNotFound answers a slug this membership does not carry,
	// including one that has just been revoked.
	ErrPrivilegeNotFound = apierr.New("privilege_not_found", "no such privilege")
	// ErrPrivilegeExists answers a slug the membership already carries. Change
	// the one that is there instead.
	ErrPrivilegeExists = apierr.New("privilege_exists", "that membership already has a privilege with that slug")
)

// Privilege is one additional privilege as the routes serve it.
type Privilege struct {
	ID   uuid.UUID
	Slug string
	// Permissions is the document, read back through internal/authz so that
	// what is served is what that package understands.
	Permissions authz.Document
	// IsTemporary and the four fields under it are the design's five, and are
	// empty on a grant that does not expire.
	IsTemporary              bool
	TemporaryMode            string
	TemporaryRange           string
	TemporaryAccessStartTime *time.Time
	TemporaryAccessEndTime   *time.Time
	// Expired says the window has closed. The row is kept and listed, marked,
	// because "who could do this last Tuesday" is a question it answers.
	Expired   bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// PrivilegeInput is a request to grant one. Permissions is the raw document
// from the body: it is parsed by internal/authz rather than by the decoder, so
// a rule this server will not accept answers permissions_invalid naming the
// rule, not a malformed body.
type PrivilegeInput struct {
	Slug        string
	Permissions json.RawMessage
	// TemporaryRange, when set, limits the grant to that long from now.
	TemporaryRange string
	TemporaryMode  string
	IsTemporary    bool
}

// PrivilegePatchInput changes one; a nil field is left alone. An empty
// temporary range clears the window, which is how a grant is made permanent.
type PrivilegePatchInput struct {
	Slug           *string
	Permissions    json.RawMessage
	TemporaryRange *string
	TemporaryMode  *string
	IsTemporary    *bool
}

// Privileges returns one page of the privileges a membership carries, oldest
// first, expired ones included and marked.
func (s *Service) Privileges(ctx context.Context, membershipID uuid.UUID, page httpx.Page) (httpx.Listing[Privilege], error) {
	got, err := s.st.ListAdditionalPrivileges(ctx, membershipID, store.PageAt(page.After, page.Limit))
	if err != nil {
		return httpx.Listing[Privilege]{}, fmt.Errorf("list privileges: %w", err)
	}
	l := httpx.PageOf(got.Rows, got.Total, got.Offset, got.Before, page, store.AdditionalPrivilegeCursorKey)
	at := s.now()
	list := make([]Privilege, 0, len(l.Rows))
	for _, r := range l.Rows {
		p, err := privilege(r, at)
		if err != nil {
			return httpx.Listing[Privilege]{}, err
		}
		list = append(list, p)
	}
	return httpx.ListingOf(l, list), nil
}

// Privilege returns one privilege of a membership by slug.
func (s *Service) Privilege(ctx context.Context, membershipID uuid.UUID, slug string) (Privilege, error) {
	row, err := s.st.GetAdditionalPrivilege(ctx, membershipID, slug)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Privilege{}, ErrPrivilegeNotFound
	case err != nil:
		return Privilege{}, fmt.Errorf("get privilege: %w", err)
	}
	return privilege(row, s.now())
}

// GrantPrivilege attaches a rule list to one membership, optionally for a
// limited time.
func (s *Service) GrantPrivilege(ctx context.Context, c auth.Caller, projectID uuid.UUID, m Membership, in PrivilegeInput) (Privilege, error) {
	slug := in.Slug
	if err := model.ValidateSlug(slug); err != nil {
		return Privilege{}, err
	}
	document, err := parseDocument(in.Permissions)
	if err != nil {
		return Privilege{}, err
	}
	window, err := s.privilegeWindow(in.IsTemporary, in.TemporaryMode, in.TemporaryRange, nil)
	if err != nil {
		return Privilege{}, err
	}
	row, err := s.st.CreateAdditionalPrivilege(ctx, store.NewAdditionalPrivilege{
		MembershipID: m.ID, Slug: slug, Permissions: document, Temporary: window,
	})
	switch {
	case errors.Is(err, store.ErrConflict):
		return Privilege{}, ErrPrivilegeExists
	case errors.Is(err, store.ErrNotFound):
		return Privilege{}, ErrMembershipNotFound
	case err != nil:
		return Privilege{}, fmt.Errorf("grant privilege: %w", err)
	}
	s.recordPrivilege(ctx, c, audit.PrivilegeGranted, projectID, m, row.ID, row.Slug)
	return privilege(row, s.now())
}

// PatchPrivilege changes one. An unchanged temporary range keeps the window it
// is already running, as an unchanged role assignment does: asking for the same
// four hours again must not start them over.
func (s *Service) PatchPrivilege(ctx context.Context, c auth.Caller, projectID uuid.UUID, m Membership, slug string, in PrivilegePatchInput) (Privilege, error) {
	current, err := s.st.GetAdditionalPrivilege(ctx, m.ID, slug)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Privilege{}, ErrPrivilegeNotFound
	case err != nil:
		return Privilege{}, fmt.Errorf("get privilege: %w", err)
	}
	patch := store.PrivilegePatch{}
	if in.Slug != nil {
		if err := model.ValidateSlug(*in.Slug); err != nil {
			return Privilege{}, err
		}
		patch.Slug = in.Slug
	}
	if in.Permissions != nil {
		document, err := parseDocument(in.Permissions)
		if err != nil {
			return Privilege{}, err
		}
		patch.Permissions = document
	}
	if in.IsTemporary != nil || in.TemporaryRange != nil || in.TemporaryMode != nil {
		temporary := current.IsTemporary
		if in.IsTemporary != nil {
			temporary = *in.IsTemporary
		}
		rng, mode := deref(current.TemporaryRange), ""
		if in.TemporaryRange != nil {
			rng = *in.TemporaryRange
		}
		if in.TemporaryMode != nil {
			mode = *in.TemporaryMode
		}
		if rng == "" {
			temporary = false
		}
		window, err := s.privilegeWindow(temporary, mode, rng, &current)
		if err != nil {
			return Privilege{}, err
		}
		patch.Window, patch.ClearWindow = window, window == nil
	}
	row, err := s.st.UpdateAdditionalPrivilege(ctx, m.ID, slug, patch)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Privilege{}, ErrPrivilegeNotFound
	case errors.Is(err, store.ErrConflict):
		return Privilege{}, ErrPrivilegeExists
	case err != nil:
		return Privilege{}, fmt.Errorf("update privilege: %w", err)
	}
	s.recordPrivilege(ctx, c, audit.PrivilegeGranted, projectID, m, row.ID, row.Slug)
	return privilege(row, s.now())
}

// RevokePrivilege removes one. The holder loses it on their next request,
// because nothing caches what they hold.
func (s *Service) RevokePrivilege(ctx context.Context, c auth.Caller, projectID uuid.UUID, m Membership, slug string) error {
	row, err := s.st.DeleteAdditionalPrivilege(ctx, m.ID, slug)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return ErrPrivilegeNotFound
	case err != nil:
		return fmt.Errorf("revoke privilege: %w", err)
	}
	s.recordPrivilege(ctx, c, audit.PrivilegeRevoked, projectID, m, row.ID, row.Slug)
	return nil
}

// privilegeWindow derives the window a privilege runs for. It is never taken
// from the request, so nobody grants themselves a start in the past or an end
// in the far future; an unchanged range keeps the window already running.
func (s *Service) privilegeWindow(temporary bool, mode, rng string, current *store.AdditionalPrivilege) (*model.TemporaryWindow, error) {
	if !temporary && rng == "" && mode == "" {
		return nil, nil
	}
	if mode != "" && mode != model.TemporaryModeRelative {
		return nil, model.ErrTemporaryRangeInvalid
	}
	d, err := model.ParseTemporaryRange(rng)
	if err != nil {
		return nil, err
	}
	if current != nil && current.IsTemporary && deref(current.TemporaryRange) == rng &&
		current.TemporaryAccessStartTime != nil && current.TemporaryAccessEndTime != nil {
		return &model.TemporaryWindow{
			Mode: model.TemporaryModeRelative, Range: rng,
			Start: *current.TemporaryAccessStartTime, End: *current.TemporaryAccessEndTime,
		}, nil
	}
	now := s.now()
	return &model.TemporaryWindow{
		Mode: model.TemporaryModeRelative, Range: rng, Start: now, End: now.Add(d),
	}, nil
}

// privilege turns one stored row into what the routes serve, marking a window
// that has closed against the service clock, the same moment the resolution
// query was asked about.
func privilege(r store.AdditionalPrivilege, at time.Time) (Privilege, error) {
	var document authz.Document
	if err := json.Unmarshal(r.Permissions, &document); err != nil {
		return Privilege{}, fmt.Errorf("read privilege permissions: %w", err)
	}
	p := Privilege{
		ID: r.ID, Slug: r.Slug, Permissions: document, IsTemporary: r.IsTemporary,
		TemporaryMode:            deref(r.TemporaryMode),
		TemporaryRange:           deref(r.TemporaryRange),
		TemporaryAccessStartTime: r.TemporaryAccessStartTime,
		TemporaryAccessEndTime:   r.TemporaryAccessEndTime,
		Expired:                  r.IsTemporary && r.TemporaryAccessEndTime != nil && !r.TemporaryAccessEndTime.After(at),
		CreatedAt:                r.CreatedAt,
		UpdatedAt:                r.UpdatedAt,
	}
	return p, nil
}

// recordPrivilege reports a grant or a revocation: who did it, whose access
// changed, which privilege and under what slug. A group is not a principal, so
// it is named as the group the change was about rather than as the target.
func (s *Service) recordPrivilege(ctx context.Context, c auth.Caller, action string, projectID uuid.UUID, m Membership, id uuid.UUID, slug string) {
	e := audit.Event{
		Action: action, Actor: c.Principal, ActorName: c.Name(),
		ProjectID: projectID, PrivilegeID: id, Role: slug, At: s.now(),
	}
	if target := m.Subject(); target.Kind == model.SubjectGroup {
		e.GroupID = target.ID
	} else {
		principal := model.Principal{Type: model.PrincipalType(target.Kind), ID: target.ID}
		e.Target = &principal
	}
	s.audit.Record(ctx, e)
}
