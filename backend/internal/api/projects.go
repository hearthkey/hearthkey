package api

import (
	"slices"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/projects"
)

// EnvironmentResponse is an environment as the API returns it.
type EnvironmentResponse struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Slug      string     `json:"slug"`
	Position  int        `json:"position"`
	CreatedAt httpx.Time `json:"createdAt"`
	UpdatedAt httpx.Time `json:"updatedAt"`
}

// NewEnvironmentResponse renders one environment.
func NewEnvironmentResponse(e model.Environment) EnvironmentResponse {
	return EnvironmentResponse{
		ID: e.ID.String(), Name: e.Name, Slug: e.Slug, Position: e.Position,
		CreatedAt: httpx.NewTime(e.CreatedAt), UpdatedAt: httpx.NewTime(e.UpdatedAt),
	}
}

// ProjectResponse is a project with its environments inline, as every
// project route returns it.
type ProjectResponse struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	// Color is the project's chip: one of the ten in model.ProjectColors.
	Color model.ProjectColor `json:"color"`
	// Organization is the organization that owns the project, null for an
	// instance-level one.
	Organization *OrganizationRef `json:"organization"`
	// MFARequiredBy is the level whose two-step requirement applies to the
	// caller acting here: "organization", "instance", or null. MFARequired is
	// true only when the organization's door refuses the caller's session for
	// want of a second step, which is why a listing can still name a project
	// they may not open and say why.
	MFARequiredBy *string `json:"mfaRequiredBy"`
	MFARequired   bool    `json:"mfaRequired"`
	// SecretOverwrite is what adding a key that is already there does:
	// "error", "warn" or "overwrite".
	SecretOverwrite model.SecretOverwrite `json:"secretOverwrite"`
	// DefaultEnvironments are the slugs of the environments a new secret is
	// offered in, in the project's order; empty leaves it to the client.
	DefaultEnvironments []string              `json:"defaultEnvironments"`
	Environments        []EnvironmentResponse `json:"environments"`
	// Roles are the caller's role slugs in this project, ViaGroups the slugs
	// of the groups the access comes through and IsMember whether they are a
	// member at all. A caller who is not a member holds no role here, which an
	// instance administrator's ?all=true listing shows as an empty list.
	Roles     []string    `json:"roles"`
	ViaGroups []string    `json:"viaGroups"`
	IsMember  bool        `json:"isMember"`
	DeletedAt *httpx.Time `json:"deletedAt"`
	// Admins is who holds the admin role here, directly or through a group:
	// set only on an instance administrator's ?all=true listing, and omitted
	// everywhere else, which is what a nil pointer says.
	Admins    *[]UserRef `json:"admins,omitempty"`
	CreatedAt httpx.Time `json:"createdAt"`
	UpdatedAt httpx.Time `json:"updatedAt"`
}

// The levels a project names as requiring a second step of the caller.
const (
	MFARequiredByOrganization = "organization"
	MFARequiredByInstance     = "instance"
)

// ProjectDoor is what the two-step requirements that bind a project come to for
// the caller reading it, which only authorisation can say: the level that
// requires a second step of them ("organization", "instance" or empty for
// none), and whether the organization's door refuses their session for want
// of one.
type ProjectDoor struct {
	RequiredBy string
	Refused    bool
}

// NewProjectResponse renders a project with what the caller holds in it.
// The standing is the zero value for somebody who is not a member, and
// carries no role for a member whose memberships carry nothing. The door is
// the caller's own answer at this project's organization.
func NewProjectResponse(p projects.Project, standing authz.Standing, member bool, door ProjectDoor) ProjectResponse {
	res := ProjectResponse{
		ID: p.ID.String(), Name: p.Name, Slug: p.Slug, Description: p.Description, Color: p.Color,
		Organization:        NewOrganizationRef(p.Organization),
		MFARequired:         door.Refused,
		SecretOverwrite:     p.SecretOverwrite,
		DefaultEnvironments: []string{},
		Environments:        make([]EnvironmentResponse, 0, len(p.Environments)),
		Roles:               roleSlugs(standing.Roles), ViaGroups: groupSlugs(standing.Groups), IsMember: member,
		DeletedAt: httpx.NewTimePtr(p.DeletedAt),
		CreatedAt: httpx.NewTime(p.CreatedAt), UpdatedAt: httpx.NewTime(p.UpdatedAt),
	}
	if door.RequiredBy != "" {
		by := door.RequiredBy
		res.MFARequiredBy = &by
	}
	for _, e := range p.Environments {
		res.Environments = append(res.Environments, NewEnvironmentResponse(e))
		if e.SecretDefault {
			res.DefaultEnvironments = append(res.DefaultEnvironments, e.Slug)
		}
	}
	return res
}

// ProjectListResponse is returned by GET /projects.
type ProjectListResponse struct {
	Projects []ProjectResponse `json:"projects"`
	httpx.PageInfo
}

// EnvironmentListResponse is returned by GET /projects/{project}/environments.
type EnvironmentListResponse struct {
	Environments []EnvironmentResponse `json:"environments"`
}

// ProjectRequest is the body of POST /projects.
type ProjectRequest struct {
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	// Color is one of the ten in model.ProjectColors; empty picks one at
	// random.
	Color model.ProjectColor `json:"color"`
	// Environments, when empty, is the three defaults, unless
	// EnvironmentsFrom names a project to copy the list from.
	Environments     []ProjectEnvironmentRequest `json:"environments"`
	EnvironmentsFrom string                      `json:"environmentsFrom"`
	// OrganizationID places the project in an organization and null makes
	// it instance-level. Absent is the caller's default: the organization
	// that owns them, else the instance.
	OrganizationID Nullable[uuid.UUID] `json:"organizationId,omitzero"`
}

// ProjectEnvironmentRequest is one environment a new project starts with.
type ProjectEnvironmentRequest struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

// PatchProjectRequest is the body of PATCH /projects/{project}; an absent
// field is left alone.
type PatchProjectRequest struct {
	Name        *string `json:"name"`
	Slug        *string `json:"slug"`
	Description *string `json:"description"`
	// OrganizationID moves the project into an organization, or out of one to
	// the instance with null. It takes effect on the next request anybody
	// makes, because what a caller may do here is resolved per request and
	// cached nowhere.
	OrganizationID Nullable[uuid.UUID] `json:"organizationId,omitzero"`
	// SecretOverwrite is "error", "warn" or "overwrite".
	SecretOverwrite *model.SecretOverwrite `json:"secretOverwrite"`
	// DefaultEnvironments replaces the whole set; [] clears it.
	DefaultEnvironments *[]string `json:"defaultEnvironments"`
	// Color is one of the ten in model.ProjectColors.
	Color *model.ProjectColor `json:"color"`
}

// RestoreProjectRequest is the body of POST /projects/{project}:restore.
type RestoreProjectRequest struct {
	// Slug renames the project as it comes back, for when the old slug has
	// been taken since.
	Slug *string `json:"slug"`
}

// NewEnvironmentListResponse renders a project's environments, in order.
func NewEnvironmentListResponse(list []model.Environment) EnvironmentListResponse {
	res := EnvironmentListResponse{Environments: make([]EnvironmentResponse, 0, len(list))}
	for _, e := range list {
		res.Environments = append(res.Environments, NewEnvironmentResponse(e))
	}
	return res
}

// NewProjectListResponse renders one page of projects with what the caller
// holds in each: roles has an entry for every project they are a member of.
// withAdmins is the listing that names who administers each project, from
// admins; every other listing omits the field.
func NewProjectListResponse(list httpx.Listing[projects.Project], roles map[uuid.UUID]authz.Standing,
	withAdmins bool, admins map[uuid.UUID][]model.User, doors map[uuid.UUID]ProjectDoor,
) ProjectListResponse {
	res := ProjectListResponse{Projects: make([]ProjectResponse, 0, len(list.Rows)), PageInfo: list.Info()}
	for _, p := range list.Rows {
		held, member := roles[p.ID]
		out := NewProjectResponse(p, held, member, doors[p.ID])
		if withAdmins {
			refs := make([]UserRef, 0, len(admins[p.ID]))
			for _, u := range admins[p.ID] {
				refs = append(refs, NewUserRef(u))
			}
			out.Admins = &refs
		}
		res.Projects = append(res.Projects, out)
	}
	return res
}

// EnvironmentRequest is the body of POST and PATCH …/environments; POST
// needs a name and a slug and PATCH leaves an absent field alone.
type EnvironmentRequest struct {
	Name     *string `json:"name"`
	Slug     *string `json:"slug"`
	Position *int    `json:"position"`
	// RewriteRules asks for the roles and privileges naming the old slug to
	// be rewritten with it. Nothing names a slug yet; it is accepted and
	// ignored until custom roles exist.
	RewriteRules bool `json:"rewriteRules"`
}

// roleSlugs is a caller's roles as the API answers them.
func roleSlugs(roles []authz.RoleSlug) []string {
	out := make([]string, 0, len(roles))
	for _, role := range roles {
		out = append(out, string(role))
	}
	return out
}

// groupSlugs names the groups a caller's access comes through, which is what
// viaGroups is wherever it is a list of slugs rather than of slugs and roles.
//
// A group that reaches a project both through its own membership and through
// its organization's is named once.
func groupSlugs(groups []authz.GroupRoles) []string {
	out := make([]string, 0, len(groups))
	for _, g := range groups {
		if !slices.Contains(out, g.Slug) {
			out = append(out, g.Slug)
		}
	}
	return out
}
