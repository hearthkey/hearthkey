package projects

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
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

// A project's roles are the four built-in ones, which are Go values, and the
// ones it wrote itself, which are rows. Both are served by the same routes and
// look the same on the way out; what differs is that a built-in role cannot be
// edited or deleted, only hidden, and a custom role cannot be hidden, only
// deleted. What a rule means stays internal/authz's throughout: this file
// validates a document by parsing it there and never reads one itself.

var (
	// ErrRoleSlugTaken answers a slug another role of the project holds.
	ErrRoleSlugTaken = apierr.New("role_slug_taken", "a role with that slug already exists in this project")
	// ErrRoleSlugReserved answers a slug that belongs to a built-in role, or
	// to the marker a membership names a custom role with, and a request to
	// change a built-in role in any way other than hiding it.
	ErrRoleSlugReserved = apierr.New("role_slug_reserved", "that role slug is reserved")
	// ErrRoleInUse answers deleting a role a membership still names. Its
	// params carry the count, so the refusal can say how many.
	ErrRoleInUse = apierr.New("role_in_use", "that role is still assigned")
	// ErrRoleHidden answers assigning a role that is hidden here, and showing
	// one the instance hides. Its params name the role.
	ErrRoleHidden = apierr.New("role_hidden", "that role is hidden")
	// Hiding admin is refused with authz.ErrRoleCannotBeHidden, which is
	// registered there because the instance-wide list raises the same refusal
	// and a code is defined once.
)

// Where a role is hidden, which is what hiddenBy answers.
const (
	// HiddenByInstance is hidden for every project by the instance settings.
	HiddenByInstance = "instance"
	// HiddenByProject is hidden by this project alone.
	HiddenByProject = "project"
)

// Role is a role as the routes serve it: a built-in one or a custom row, with
// the rules it carries, how many memberships name it, and whether it is hidden
// from the pickers and at which level.
type Role struct {
	// ID is the row's, nil for a built-in role, which has none.
	ID          *uuid.UUID
	Slug        string
	Name        string
	Description string
	BuiltIn     bool
	Permissions authz.Document
	// AssignedCount is how many assignments name it, expired ones included.
	AssignedCount int
	// Hidden says it is not offered in a picker and cannot be newly assigned;
	// HiddenBy says at which level, and is empty when it is not hidden. Hiding
	// never changes what the role means or what its holders may do.
	Hidden    bool
	HiddenBy  string
	CreatedAt *time.Time
	UpdatedAt *time.Time
}

// RoleInputCreate is a request to write a custom role. Permissions is the raw
// document from the body: it is parsed by internal/authz rather than by the
// decoder, so a rule this server will not accept answers permissions_invalid
// naming the rule, not a malformed body.
type RoleInputCreate struct {
	Slug        string
	Name        string
	Description string
	Permissions json.RawMessage
}

// RolePatchInput changes a custom role; a nil field is left alone.
type RolePatchInput struct {
	Slug        *string
	Name        *string
	Description *string
	Permissions json.RawMessage
}

// hidden is which built-in roles are out of the pickers: the instance's list,
// which applies to every project, and this project's own. The instance list is
// a ceiling, so a project can hide more and can never show what it hides.
type hidden struct {
	instance []string
	project  []string
}

// by reports whether a slug is hidden and at which level. The instance is
// checked first because it is the one a project cannot undo.
func (h hidden) by(slug authz.RoleSlug) (bool, string) {
	switch {
	case slices.Contains(h.instance, string(slug)):
		return true, HiddenByInstance
	case slices.Contains(h.project, string(slug)):
		return true, HiddenByProject
	}
	return false, ""
}

// hiddenRoles reads both lists. A slug that is not a hideable built-in role is
// dropped from either of them: admin can never be hidden, and a custom role is
// deleted rather than hidden, so a stray entry must not take a role away.
func (s *Service) hiddenRoles(ctx context.Context, projectID uuid.UUID) (hidden, error) {
	instance, err := s.st.InstanceHiddenRoles(ctx)
	if err != nil {
		return hidden{}, fmt.Errorf("instance hidden roles: %w", err)
	}
	project, err := s.st.ProjectHiddenRoles(ctx, projectID)
	if err != nil {
		return hidden{}, fmt.Errorf("project hidden roles: %w", err)
	}
	return hidden{instance: hideable(instance), project: hideable(project)}, nil
}

// hideable keeps the slugs that name a built-in role that may be hidden.
func hideable(slugs []string) []string {
	out := make([]string, 0, len(slugs))
	for _, slug := range slugs {
		if authz.Hideable(authz.RoleSlug(slug)) {
			out = append(out, slug)
		}
	}
	return out
}

// Roles returns one page of a project's roles whose name or slug contains
// search, and how many roles that is across every page. The built-in ones
// come first, in their fixed order and marked, then the project's own in slug
// order; they are one sequence, so a page may hold both and the cursor may
// point into either part.
func (s *Service) Roles(ctx context.Context, projectID uuid.UUID, search string, page httpx.Page) (httpx.Listing[Role], error) {
	hid, err := s.hiddenRoles(ctx, projectID)
	if err != nil {
		return httpx.Listing[Role]{}, err
	}
	builtIns := make([]Role, 0, len(authz.BuiltInProjectRoles()))
	for _, b := range authz.BuiltInProjectRoles() {
		if role := builtInRole(b, hid); containsFold(search, role.Name, role.Slug) {
			builtIns = append(builtIns, role)
		}
	}
	// Where the cursor falls: none, into the built-ins (whose position is
	// found here, since they are Go values), or into the custom roles.
	part, after, _ := strings.Cut(page.After, "\x1f")
	start, custom := 0, false
	customAfter := ""
	switch {
	case page.After == "":
	case part == roleCursorBuiltIn:
		// The built-ins after the one named; a slug that is none of them
		// starts the custom part, since a cursor grants nothing of its own.
		start = len(builtIns)
		if i := slices.IndexFunc(builtIns, func(r Role) bool { return r.Slug == after }); i >= 0 {
			start = i + 1
		}
	case part == roleCursorCustom:
		custom, customAfter = true, after
	default:
		custom, customAfter = true, page.After
	}

	list := make([]Role, 0, page.Rows())
	var query store.PageQuery
	if custom {
		// The page is custom roles alone, and so, as far as it reaches back
		// that far, is the previous one.
		query = store.PageAt(customAfter, page.Limit)
	} else {
		// The built-ins after the cursor, and custom roles from their start
		// for whatever room is left; everything before the page is built-in.
		list = append(list, builtIns[start:min(len(builtIns), start+page.Rows())]...)
		query = store.PageQuery{Limit: page.Rows() - len(list)}
	}
	got, err := s.st.ListProjectRoles(ctx, projectID, search, query)
	if err != nil {
		return httpx.Listing[Role]{}, fmt.Errorf("list roles: %w", err)
	}
	ids := make([]uuid.UUID, 0, len(got.Rows))
	for _, r := range got.Rows {
		ids = append(ids, r.ID)
	}
	counts, err := s.st.CountCustomRoleAssignments(ctx, ids)
	if err != nil {
		return httpx.Listing[Role]{}, fmt.Errorf("count assignments: %w", err)
	}
	for _, r := range got.Rows {
		role, err := customRole(r, counts[r.ID])
		if err != nil {
			return httpx.Listing[Role]{}, err
		}
		list = append(list, role)
	}

	// The row the previous page follows is page.Limit+1 rows back from the
	// cursor: a custom role when that many custom ones come before it,
	// otherwise a built-in, found by its place in the whole sequence.
	offset, before := start, (*Role)(nil)
	if custom {
		offset = len(builtIns) + got.Offset
		if got.Before != nil {
			before = &Role{Slug: got.Before.Slug}
		}
	}
	if at := offset - page.Limit - 1; before == nil && at >= 0 && at < len(builtIns) {
		before = &builtIns[at]
	}
	return httpx.PageOf(list, len(builtIns)+got.Total, offset, before, page, roleCursorKey), nil
}

// The two parts of the role sequence a cursor can point into.
const (
	roleCursorBuiltIn = "b"
	roleCursorCustom  = "c"
)

// roleCursorKey is the sort key a role listing pages on: which part of the
// sequence the role is in, and its slug.
func roleCursorKey(r Role) string {
	if r.BuiltIn {
		return roleCursorBuiltIn + "\x1f" + r.Slug
	}
	return roleCursorCustom + "\x1f" + r.Slug
}

// containsFold is ?search= for rows that are Go values rather than rows of a
// query: whether any of the fields contains search, ignoring case, and true
// when search is empty, as the store's ILIKE match is.
func containsFold(search string, fields ...string) bool {
	if search == "" {
		return true
	}
	needle := strings.ToLower(search)
	for _, f := range fields {
		if strings.Contains(strings.ToLower(f), needle) {
			return true
		}
	}
	return false
}

// Role returns one role of a project by slug, built-in or custom.
func (s *Service) Role(ctx context.Context, projectID uuid.UUID, slug string) (Role, error) {
	if b, ok := authz.BuiltInProjectRole(authz.RoleSlug(slug)); ok {
		hid, err := s.hiddenRoles(ctx, projectID)
		if err != nil {
			return Role{}, err
		}
		return builtInRole(b, hid), nil
	}
	row, err := s.st.GetProjectRole(ctx, projectID, slug)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Role{}, authz.ErrRoleNotFound
	case err != nil:
		return Role{}, fmt.Errorf("get role: %w", err)
	}
	counts, err := s.st.CountCustomRoleAssignments(ctx, []uuid.UUID{row.ID})
	if err != nil {
		return Role{}, fmt.Errorf("count assignments: %w", err)
	}
	return customRole(row, counts[row.ID])
}

// CreateRole writes a custom role.
func (s *Service) CreateRole(ctx context.Context, c auth.Caller, projectID uuid.UUID, in RoleInputCreate) (Role, error) {
	name, err := model.NormalizeName(in.Name)
	if err != nil {
		return Role{}, err
	}
	description, err := model.NormalizeDescription(in.Description)
	if err != nil {
		return Role{}, err
	}
	slug := in.Slug
	if slug == "" {
		slug = model.SlugFrom(name)
	}
	if err := validateRoleSlug(slug); err != nil {
		return Role{}, err
	}
	document, err := parseDocument(in.Permissions)
	if err != nil {
		return Role{}, err
	}
	row, err := s.st.CreateProjectRole(ctx, store.NewProjectRole{
		ProjectID: projectID, Name: name, Slug: slug, Description: description, Permissions: document,
	})
	switch {
	case errors.Is(err, store.ErrConflict):
		return Role{}, ErrRoleSlugTaken
	case err != nil:
		return Role{}, fmt.Errorf("create role: %w", err)
	}
	s.recordRole(ctx, c, audit.RoleCreated, projectID, row.Slug, nil, row.Permissions)
	return customRole(row, 0)
}

// PatchRole changes a custom role. A built-in one is not editable: the routes
// send a hide or a show there instead.
func (s *Service) PatchRole(ctx context.Context, c auth.Caller, projectID uuid.UUID, slug string, in RolePatchInput) (Role, error) {
	if authz.ReservedRoleSlug(authz.RoleSlug(slug)) {
		return Role{}, ErrRoleSlugReserved
	}
	before, err := s.st.GetProjectRole(ctx, projectID, slug)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Role{}, authz.ErrRoleNotFound
	case err != nil:
		return Role{}, fmt.Errorf("get role: %w", err)
	}
	patch := store.RolePatch{}
	if in.Name != nil {
		name, err := model.NormalizeName(*in.Name)
		if err != nil {
			return Role{}, err
		}
		patch.Name = &name
	}
	if in.Description != nil {
		description, err := model.NormalizeDescription(*in.Description)
		if err != nil {
			return Role{}, err
		}
		patch.Description = &description
	}
	if in.Slug != nil {
		if err := validateRoleSlug(*in.Slug); err != nil {
			return Role{}, err
		}
		patch.Slug = in.Slug
	}
	if in.Permissions != nil {
		document, err := parseDocument(in.Permissions)
		if err != nil {
			return Role{}, err
		}
		patch.Permissions = document
	}
	row, err := s.st.UpdateProjectRole(ctx, projectID, slug, patch)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Role{}, authz.ErrRoleNotFound
	case errors.Is(err, store.ErrConflict):
		return Role{}, ErrRoleSlugTaken
	case err != nil:
		return Role{}, fmt.Errorf("update role: %w", err)
	}
	s.recordRole(ctx, c, audit.RoleUpdated, projectID, row.Slug, before.Permissions, row.Permissions)
	counts, err := s.st.CountCustomRoleAssignments(ctx, []uuid.UUID{row.ID})
	if err != nil {
		return Role{}, fmt.Errorf("count assignments: %w", err)
	}
	return customRole(row, counts[row.ID])
}

// DeleteRole removes a custom role. One that is assigned anywhere stays, with
// the count in the refusal: deleting it would take somebody's access away
// without anybody saying so.
func (s *Service) DeleteRole(ctx context.Context, c auth.Caller, projectID uuid.UUID, slug string) error {
	if authz.ReservedRoleSlug(authz.RoleSlug(slug)) {
		return ErrRoleSlugReserved
	}
	row, err := s.st.GetProjectRole(ctx, projectID, slug)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return authz.ErrRoleNotFound
	case err != nil:
		return fmt.Errorf("get role: %w", err)
	}
	counts, err := s.st.CountCustomRoleAssignments(ctx, []uuid.UUID{row.ID})
	if err != nil {
		return fmt.Errorf("count assignments: %w", err)
	}
	if n := counts[row.ID]; n > 0 {
		return ErrRoleInUse.With(map[string]any{"count": n})
	}
	if _, err := s.st.DeleteProjectRole(ctx, projectID, slug); err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			return authz.ErrRoleNotFound
		case errors.Is(err, store.ErrConflict):
			// An assignment was written between the count and the delete.
			return ErrRoleInUse.With(map[string]any{"count": 1})
		}
		return fmt.Errorf("delete role: %w", err)
	}
	s.recordRole(ctx, c, audit.RoleDeleted, projectID, slug, row.Permissions, nil)
	return nil
}

// SetRoleHidden takes a built-in role out of this project's pickers or puts it
// back. Hiding removes a choice and never access: the resolution query does not
// read the list, so whoever already holds the role keeps what it grants.
func (s *Service) SetRoleHidden(ctx context.Context, c auth.Caller, projectID uuid.UUID, slug string, hide bool) (Role, error) {
	role, ok := authz.BuiltInProjectRole(authz.RoleSlug(slug))
	if !ok {
		return Role{}, authz.ErrRoleNotFound
	}
	if !role.Hideable {
		return Role{}, authz.ErrRoleCannotBeHidden
	}
	hid, err := s.hiddenRoles(ctx, projectID)
	if err != nil {
		return Role{}, err
	}
	if !hide && slices.Contains(hid.instance, slug) {
		// The instance list is a ceiling: a project may hide more and may not
		// show what the instance hides.
		return Role{}, ErrRoleHidden.With(map[string]any{"role": slug})
	}
	list := slices.Clone(hid.project)
	switch held := slices.Contains(list, slug); {
	case hide && !held:
		list = append(list, slug)
		slices.Sort(list)
	case !hide && held:
		list = slices.DeleteFunc(list, func(s string) bool { return s == slug })
	default:
		// Already where it was asked to be; the answer is the role as it
		// stands, and nothing is recorded.
		return builtInRole(role, hid), nil
	}
	if err := s.st.SetProjectHiddenRoles(ctx, projectID, list); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return Role{}, ErrProjectNotFound
		}
		return Role{}, fmt.Errorf("set hidden roles: %w", err)
	}
	action := audit.RoleShown
	if hide {
		action = audit.RoleHidden
	}
	s.recordRole(ctx, c, action, projectID, slug, nil, nil)
	hid.project = list
	return builtInRole(role, hid), nil
}

// builtInRole is one built-in role as the routes serve it.
func builtInRole(b authz.BuiltInRole, hid hidden) Role {
	role := Role{
		Slug: string(b.Slug), Name: b.Name, Description: b.Description, BuiltIn: true,
		Permissions: b.Permissions,
	}
	if role.Permissions == nil {
		role.Permissions = authz.Document{}
	}
	role.Hidden, role.HiddenBy = hid.by(b.Slug)
	return role
}

// customRole is one stored role as the routes serve it. A stored document was
// validated on the way in, so anything unreadable here is a broken row.
func customRole(r model.ProjectRole, assigned int) (Role, error) {
	var document authz.Document
	if err := json.Unmarshal(r.Permissions, &document); err != nil {
		return Role{}, fmt.Errorf("read role permissions: %w", err)
	}
	id, created, updated := r.ID, r.CreatedAt, r.UpdatedAt
	return Role{
		ID: &id, Slug: r.Slug, Name: r.Name, Description: r.Description,
		Permissions: document, AssignedCount: assigned,
		CreatedAt: &created, UpdatedAt: &updated,
	}, nil
}

// validateRoleSlug checks the grammar and the five reserved slugs: the four
// built-in roles and the marker a membership names a custom role with, which a
// role of that name would make unaddressable.
func validateRoleSlug(slug string) error {
	if err := model.ValidateSlug(slug); err != nil {
		return err
	}
	if authz.ReservedRoleSlug(authz.RoleSlug(slug)) {
		return ErrRoleSlugReserved
	}
	return nil
}

// parseDocument reads a permission document from a request body and hands back
// the bytes to store, which are the document as internal/authz writes it rather
// than as the request spelled it. A missing document is an empty rule list: a
// role that grants nothing yet is a reasonable thing to create.
func parseDocument(raw json.RawMessage) ([]byte, error) {
	document := authz.Document{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &document); err != nil {
			return nil, err
		}
	}
	if err := document.Validate(); err != nil {
		return nil, err
	}
	out, err := json.Marshal(document)
	if err != nil {
		return nil, fmt.Errorf("write permissions: %w", err)
	}
	return out, nil
}

// recordRole reports a change to a role: who did it, which role, and a hash of
// the documents before and after rather than the documents themselves. A
// stored audit log, when it exists, can hold the whole diff.
func (s *Service) recordRole(ctx context.Context, c auth.Caller, action string, projectID uuid.UUID, slug string, before, after []byte) {
	s.audit.Record(ctx, audit.Event{
		Action: action, Actor: c.Principal, ActorName: c.Name(),
		ProjectID: projectID, Role: slug, At: s.now(),
		DocumentBefore: documentHash(before), DocumentAfter: documentHash(after),
	})
}

// documentHash is the first eight hex characters of a document's SHA-256,
// which is enough to see that two of them differ and carries none of the
// rules. An absent document has no hash.
func documentHash(document []byte) string {
	if document == nil {
		return ""
	}
	sum := sha256.Sum256(document)
	return hex.EncodeToString(sum[:4])
}
