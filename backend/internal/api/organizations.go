package api

import (
	"encoding/json"
	"time"

	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/license"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// OrganizationResponse is an organization as every organization route answers
// it, with the caller's own standing there.
type OrganizationResponse struct {
	ID          string `json:"id"`
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// Roles are the caller's organization roles there, ViaGroups the slugs
	// of the groups any of them came through and IsMember whether they hold
	// an organization membership at all. Privileges and ProjectRoles are what
	// they hold beyond a role and in every project the organization owns.
	Roles        []string       `json:"roles"`
	Privileges   authz.Document `json:"privileges"`
	ProjectRoles []string       `json:"projectRoles"`
	ViaGroups    []string       `json:"viaGroups"`
	IsMember     bool           `json:"isMember"`
	// Counts is what it owns that is live.
	Counts    OrganizationCountsResponse `json:"counts"`
	DeletedAt *httpx.Time                `json:"deletedAt"`
	CreatedBy *UserRef                   `json:"createdBy"`
	CreatedAt httpx.Time                 `json:"createdAt"`
	UpdatedAt httpx.Time                 `json:"updatedAt"`
	// Admins is who holds its admin role, directly or through a group: set
	// only on an instance administrator's ?all=true listing, and omitted
	// everywhere else, which is what a nil pointer says.
	Admins *[]UserRef `json:"admins,omitempty"`
}

// OrganizationCountsResponse is what an organization owns that is live.
type OrganizationCountsResponse struct {
	Projects   int `json:"projects"`
	Users      int `json:"users"`
	Identities int `json:"identities"`
	Groups     int `json:"groups"`
}

// NewOrganizationResponse renders an organization with where the caller stands
// in it, what it owns, and who created it (nil once that row is gone).
func NewOrganizationResponse(o model.Organization, standing authz.OrganizationResolution, counts model.OrganizationCounts, createdBy *model.User) OrganizationResponse {
	res := OrganizationResponse{
		ID: o.ID.String(), Slug: o.Slug, Name: o.Name, Description: o.Description,
		Roles: roleSlugs(standing.Roles), Privileges: standing.Privileges, ProjectRoles: roleSlugs(standing.ProjectRoles),
		ViaGroups: groupSlugs(standing.ViaGroups), IsMember: standing.Member,
		Counts: OrganizationCountsResponse{
			Projects: counts.Projects, Users: counts.Users, Identities: counts.Identities, Groups: counts.Groups,
		},
		DeletedAt: httpx.NewTimePtr(o.DeletedAt),
		CreatedAt: httpx.NewTime(o.CreatedAt), UpdatedAt: httpx.NewTime(o.UpdatedAt),
	}
	if createdBy != nil {
		ref := NewUserRef(*createdBy)
		res.CreatedBy = &ref
	}
	return res
}

// WithAdmins names who administers the organization, for the instance
// administrator's listing.
func (r OrganizationResponse) WithAdmins(admins []model.User) OrganizationResponse {
	refs := make([]UserRef, 0, len(admins))
	for _, u := range admins {
		refs = append(refs, NewUserRef(u))
	}
	r.Admins = &refs
	return r
}

// OrganizationStandingResponse is one organization the caller holds a
// membership of, on /auth/me and /account: the organization, its built-in
// roles they hold, the groups those came through, whether it owns them, and
// what they may create there, resolved.
type OrganizationStandingResponse struct {
	ID                  string   `json:"id"`
	Slug                string   `json:"slug"`
	Name                string   `json:"name"`
	Roles               []string `json:"roles"`
	ViaGroups           []string `json:"viaGroups"`
	Owner               bool     `json:"owner"`
	CanCreateProjects   bool     `json:"canCreateProjects"`
	CanCreateIdentities bool     `json:"canCreateIdentities"`
}

// NewOrganizationStandingResponses renders where the caller stands in each of
// their organizations.
func NewOrganizationStandingResponses(list []auth.OrganizationStanding) []OrganizationStandingResponse {
	out := make([]OrganizationStandingResponse, 0, len(list))
	for _, s := range list {
		out = append(out, OrganizationStandingResponse{
			ID: s.Organization.ID.String(), Slug: s.Organization.Slug, Name: s.Organization.Name,
			Roles: roleSlugs(s.Resolution.Roles), ViaGroups: groupSlugs(s.Resolution.ViaGroups), Owner: s.Owner,
			CanCreateProjects:   s.Resolution.Allowed(authz.SubjectProject, authz.ActionCreate),
			CanCreateIdentities: s.Resolution.Allowed(authz.SubjectIdentity, authz.ActionCreate),
		})
	}
	return out
}

// LicenseBannerResponse is the licence state an organization page shows a
// banner from, for somebody who may not read the licence page: the state, and
// in grace the moment it lapses.
type LicenseBannerResponse struct {
	State    string      `json:"state"`
	LapsesAt *httpx.Time `json:"lapsesAt"`
}

// NewLicenseBannerResponse renders the banner from the licence's status.
func NewLicenseBannerResponse(st license.Status) LicenseBannerResponse {
	res := LicenseBannerResponse{State: string(st.State)}
	if st.State == license.StateGrace {
		res.LapsesAt = httpx.NewTimePtr(st.GraceEndsAt)
	}
	return res
}

// OrganizationListResponse is returned by GET /organizations.
type OrganizationListResponse struct {
	Organizations []OrganizationResponse `json:"organizations"`
	License       LicenseBannerResponse  `json:"license"`
	httpx.PageInfo
}

// CreateOrganizationRequest is the body of POST /organizations.
type CreateOrganizationRequest struct {
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	// FirstAdmin is who administers it from the start; absent is the caller.
	FirstAdmin *FirstAdminRequest `json:"firstAdmin"`
	// SendMail is for an emailed first administrator; default true.
	SendMail *bool `json:"sendMail"`
}

// FirstAdminRequest names an organization's first administrator: "self", an
// instance-level "user" by id, or an "email" to invite.
type FirstAdminRequest struct {
	Type  string `json:"type"`
	ID    string `json:"id"`
	Email string `json:"email"`
}

// CreateOrganizationResponse is returned by POST /organizations: the
// organization, and the invitation an emailed first administrator was sent,
// null otherwise.
type CreateOrganizationResponse struct {
	Organization OrganizationResponse `json:"organization"`
	Invite       *InviteResponse      `json:"invite"`
}

// PatchOrganizationRequest is the body of PATCH /organizations/{org}; an
// absent field is left alone.
type PatchOrganizationRequest struct {
	Name        *string `json:"name"`
	Slug        *string `json:"slug"`
	Description *string `json:"description"`
}

// RestoreOrganizationRequest is the body of POST /organizations/{org}:restore.
type RestoreOrganizationRequest struct {
	// Slug renames it as it comes back, for when the old slug has been taken.
	Slug *string `json:"slug"`
}

// OrganizationPolicyResponse is an organization's policy, with the read-only
// numbers an editor shows beside it. Durations are whole seconds, null for the
// instance's own.
type OrganizationPolicyResponse struct {
	RequireMFA           string   `json:"requireMfa"`
	SessionIdleTimeout   *int64   `json:"sessionIdleTimeout"`
	SessionMaxLifetime   *int64   `json:"sessionMaxLifetime"`
	IdentityTokenTTL     *int64   `json:"identityTokenTtl"`
	AllowExternalMembers bool     `json:"allowExternalMembers"`
	HiddenRoles          []string `json:"hiddenRoles"`
	// ExternalMemberCount is how many memberships instance-level principals
	// hold in the organization or its projects.
	ExternalMemberCount int                  `json:"externalMemberCount"`
	InstanceLimits      PolicyLimitsResponse `json:"instanceLimits"`
	UpdatedAt           httpx.Time           `json:"updatedAt"`
}

// PolicyLimitsResponse is the ceilings a policy duration lives under, in
// seconds, so an editor need not know them.
type PolicyLimitsResponse struct {
	SessionIdleTimeout  int64 `json:"sessionIdleTimeout"`
	SessionMaxLifetime  int64 `json:"sessionMaxLifetime"`
	IdentityTokenTTL    int64 `json:"identityTokenTtl"`
	IdentityTokenTTLMin int64 `json:"identityTokenTtlMin"`
}

// NewOrganizationPolicyResponse renders an organization's policy.
func NewOrganizationPolicyResponse(o model.Organization, externalMembers int) OrganizationPolicyResponse {
	hidden := o.HiddenRoles
	if hidden == nil {
		hidden = []string{}
	}
	return OrganizationPolicyResponse{
		RequireMFA:         string(o.RequireMFA),
		SessionIdleTimeout: durationSeconds(o.SessionIdleTimeout), SessionMaxLifetime: durationSeconds(o.SessionMaxLifetime),
		IdentityTokenTTL:     durationSeconds(o.IdentityTokenTTL),
		AllowExternalMembers: o.AllowExternalMembers, HiddenRoles: hidden,
		ExternalMemberCount: externalMembers,
		InstanceLimits: PolicyLimitsResponse{
			SessionIdleTimeout:  int64(model.MaxSessionIdleTimeout / time.Second),
			SessionMaxLifetime:  int64(model.MaxSessionMaxLifetime / time.Second),
			IdentityTokenTTL:    int64(model.MaxIdentityTokenTTL / time.Second),
			IdentityTokenTTLMin: int64(model.MinPolicyDuration / time.Second),
		},
		UpdatedAt: httpx.NewTime(o.UpdatedAt),
	}
}

func durationSeconds(d *time.Duration) *int64 {
	if d == nil {
		return nil
	}
	n := int64(*d / time.Second)
	return &n
}

// PatchPolicyRequest is the body of PATCH /organizations/{org}/policy; an
// absent field is left alone and a null duration puts back the instance's.
type PatchPolicyRequest struct {
	RequireMFA           *string         `json:"requireMfa"`
	SessionIdleTimeout   Nullable[int64] `json:"sessionIdleTimeout,omitzero"`
	SessionMaxLifetime   Nullable[int64] `json:"sessionMaxLifetime,omitzero"`
	IdentityTokenTTL     Nullable[int64] `json:"identityTokenTtl,omitzero"`
	AllowExternalMembers *bool           `json:"allowExternalMembers"`
	HiddenRoles          *[]string       `json:"hiddenRoles"`
}

// GuardrailResponse is one of an organization's guardrails: a forbid-only rule
// list in the project grammar, binding every principal of one kind in its
// projects.
type GuardrailResponse struct {
	ID          string         `json:"id"`
	Slug        string         `json:"slug"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	AppliesTo   string         `json:"appliesTo"`
	Permissions authz.Document `json:"permissions"`
	CreatedBy   *UserRef       `json:"createdBy"`
	CreatedAt   httpx.Time     `json:"createdAt"`
	UpdatedAt   httpx.Time     `json:"updatedAt"`
}

// NewGuardrailResponse renders one guardrail, its document already read and
// whoever created it, nil once they are gone.
func NewGuardrailResponse(g model.Guardrail, permissions authz.Document, createdBy *model.User) GuardrailResponse {
	if permissions == nil {
		permissions = authz.Document{}
	}
	res := GuardrailResponse{
		ID: g.ID.String(), Slug: g.Slug, Name: g.Name, Description: g.Description, AppliesTo: string(g.AppliesTo),
		Permissions: permissions, CreatedAt: httpx.NewTime(g.CreatedAt), UpdatedAt: httpx.NewTime(g.UpdatedAt),
	}
	if createdBy != nil {
		ref := NewUserRef(*createdBy)
		res.CreatedBy = &ref
	}
	return res
}

// GuardrailListResponse is one page of an organization's guardrails, in slug
// order.
type GuardrailListResponse struct {
	Guardrails []GuardrailResponse `json:"guardrails"`
	httpx.PageInfo
}

// GuardrailRequest is the body of POST and PATCH
// /organizations/{org}/guardrails[/{slug}]: on POST the slug, appliesTo and
// permissions are required and the name defaults to the slug; on PATCH an
// absent field is left alone.
type GuardrailRequest struct {
	Slug        *string         `json:"slug"`
	Name        *string         `json:"name"`
	Description *string         `json:"description"`
	AppliesTo   *string         `json:"appliesTo"`
	Permissions json.RawMessage `json:"permissions"`
}
