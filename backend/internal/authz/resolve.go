package authz

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// Resolving access is answering, for one caller and one project, what they may
// do there. It is one query — the memberships that caller holds of that
// project and the role assignments in force — and an expansion of the role
// slugs into the rules they stand for, which happens here because built-in
// roles are Go values rather than rows.
//
// Nothing is remembered between calls, so a membership that is removed or a
// grant that expires takes effect on the caller's next call, with no
// invalidation to get wrong. When a deployment shows it matters, the cache key
// is the membership set's updated_at.

// Grants is what resolution needs from storage: where one principal stands in
// one project. It is an interface because this package reads rules and nothing
// else — no HTTP, no database — so whoever holds the store answers it, and the
// window of a temporary assignment is filtered in that query rather than here.
type Grants interface {
	// ProjectStanding reports whether the principal holds a membership of the
	// project — their own or one held by a group they are in — which roles
	// the assignments in force right now carry, and the documents of the
	// additional privileges in force on them. Membership is a separate answer
	// because a membership carrying nothing is a member who may do nothing,
	// not a stranger.
	ProjectStanding(ctx context.Context, project uuid.UUID, principal model.Principal) (Standing, error)
}

// Standing is storage's answer: whether there is a membership at all, the role
// slugs its live assignments name, the grants behind them, the additional
// privileges in force, and the groups any of them came through.
//
// For a project, the memberships that reach it are its own, held directly or
// through a group, and, when an organization owns it, that organization's
// memberships held the same way, of which only the project roles and project
// privileges count here. An organization role alone makes nobody a member of
// a project. For an organization, the roles and privileges are the ones that
// govern the organization itself, and ProjectRoles names what it applies in
// its projects.
type Standing struct {
	// Member is true when the principal holds a membership of the project,
	// whatever it carries — their own, or one held by a group they are in — or
	// an organization membership whose project roles or project privileges
	// reach it.
	Member bool
	// Roles are the slugs of the assignments in force, in no particular order,
	// each named once. They are the union of the direct membership's and every
	// group's, which is what makes a caller's rules the union of the two. A
	// custom role is named by its own slug, not by the marker it is stored as.
	Roles []RoleSlug
	// Groups are the groups the access also comes through, in slug order, each
	// with the roles its own membership carries. Storage reports it so that a
	// client can say where a role came from; it never changes a verdict,
	// because the rules are the union either way.
	Groups []GroupRoles
	// RoleGrants is one entry per assignment in force, which is what says where
	// each of them came from and carries a custom role's document. The same
	// role can appear twice, held directly and through a group; its rules are
	// still read once.
	RoleGrants []Grant
	// Privileges are the additional privileges in force: a rule list attached
	// to the membership itself rather than to a role, so that a one-off grant
	// needs no one-off role. They are the union of the direct membership's and
	// every group's, as the roles are. An expired one is not here, because the
	// query that read it filtered by its window.
	Privileges []Grant
	// ProjectRoles is asked of an organization only: the slugs of the project
	// roles its memberships the principal holds apply, live, in every project
	// it owns. It decides nothing at the organization.
	ProjectRoles []RoleSlug
	// Guardrails are forbid-only rule lists the project's organization binds
	// this principal's type with, appended after everything else when the
	// rules are expanded. Storage fills it; empty until an organization has
	// guardrails to read.
	Guardrails []Grant
}

// Grant is one thing a membership carries in force right now: a role
// assignment, an additional privilege, or an organization's guardrail.
type Grant struct {
	// Slug is the role's slug — a built-in one, or a custom role's own — or the
	// privilege's or the guardrail's slug.
	Slug RoleSlug
	// CustomRoleID is the custom role's row, nil for a built-in role and for
	// anything that is not a role. A project's role and its organization's can
	// share a slug, so a custom role is told apart by its id.
	CustomRoleID *uuid.UUID
	// Group is the slug of the group whose membership carries it, empty when
	// the principal's own membership does.
	Group string
	// Organization is the slug of the organization whose membership carries
	// it, empty when the project's own membership does. A guardrail names the
	// organization that binds it.
	Organization string
	// Permissions is the document: a custom role's rule list, or a privilege's.
	// It is nil for a built-in role, whose rules are Go values rather than
	// stored bytes.
	Permissions Document
	// EndsAt is when a temporary grant runs out, nil when it does not expire.
	// The query that read it has already filtered by the window; this is for a
	// response that says how long is left, never for a decision.
	EndsAt *time.Time
}

// GroupRoles is one group a principal's access comes through and the roles
// that group's membership carries.
type GroupRoles struct {
	Slug string
	// Organization is the slug of the organization whose membership the group
	// holds, when its access to the project comes through that organization
	// rather than through a membership of the project itself.
	Organization string
	Roles        []RoleSlug
}

// Resolution is what a caller may do in one project: whether they are a member
// at all, the roles they hold, and the flat rule list those roles stand for.
// Handlers ask it questions; they never read the rules themselves.
type Resolution struct {
	// Member says the caller holds a membership. A caller who does not is told
	// the project does not exist, so project slugs cannot be probed.
	Member bool
	// Roles are the slugs the caller holds, which is what the API answers with
	// and a client shows; it is never what a decision is made from.
	Roles []RoleSlug
	// Rules is every role's document, concatenated. Order never changes a
	// verdict, because a forbid rule always wins.
	Rules Document
	// ViaGroups is which of the roles came through a group rather than through
	// the caller's own membership, in slug order. Nothing here decides
	// anything, because a caller's rules are the union of the two whatever
	// their source.
	ViaGroups []GroupRoles
	// Origins says where each stretch of Rules came from, in the order the
	// rules were concatenated. It is what the access explainer answers "source",
	// "slug" and "via" from; no decision reads it.
	Origins []Origin
}

// Origin is one role, privilege or guardrail and the stretch of Rules it
// contributed.
type Origin struct {
	// Source is SourceRole, SourcePrivilege or SourceGuardrail.
	Source string
	// Slug is the role's, the privilege's or the guardrail's slug.
	Slug string
	// Via is how it is held: ViaDirect, "group:" and a group's slug,
	// "organization:" and an organization's slug, the two together, or, for a
	// guardrail, "guardrail:" and the organization and guardrail slugs.
	Via string
	// Start is where this document's rules begin in Rules and Count how many
	// of them there are.
	Start, Count int
}

// Where a matched rule came from, in the words the API answers with.
const (
	// SourceRole is a rule from a role, built-in or custom.
	SourceRole = "role"
	// SourcePrivilege is a rule from an additional privilege.
	SourcePrivilege = "privilege"
	// SourceGuardrail is a rule from an organization's guardrail.
	SourceGuardrail = "guardrail"
	// ViaDirect is a grant the principal's own membership carries.
	ViaDirect = "direct"
	// ViaGroupPrefix and a group's slug is a grant that group's membership
	// carries.
	ViaGroupPrefix = "group:"
	// ViaOrganizationPrefix and an organization's slug is a grant that
	// organization's membership carries into one of its projects; with a group
	// after it, the group holds that membership.
	ViaOrganizationPrefix = "organization:"
	// ViaGuardrailPrefix, the organization's slug, a slash and the
	// guardrail's slug is a forbid rule the organization binds.
	ViaGuardrailPrefix = "guardrail:"
)

// via is how a grant is reported: directly, through the group that carries
// it, through the organization whose membership carries it, or through a group
// holding that organization membership.
func via(g Grant) string {
	switch {
	case g.Organization != "" && g.Group != "":
		return ViaOrganizationPrefix + g.Organization + " " + ViaGroupPrefix + g.Group
	case g.Organization != "":
		return ViaOrganizationPrefix + g.Organization
	case g.Group != "":
		return ViaGroupPrefix + g.Group
	}
	return ViaDirect
}

// indirection orders the ways a grant can be held, nearest first, which is
// the one the explainer reports when the same role is held several ways.
func indirection(g Grant) int {
	n := 0
	if g.Group != "" {
		n++
	}
	if g.Organization != "" {
		n += 2
	}
	return n
}

// Standing is the resolution read back as storage reported it, for a response
// that names the caller's roles and where they came from without asking again.
func (r Resolution) Standing() Standing {
	return Standing{Member: r.Member, Roles: r.Roles, Groups: r.ViaGroups}
}

// Explain says which role or privilege the rule at this index of Rules came
// from, and where that rule sits in that document. It is what turns a Decision
// into the answer "why can this person see that".
func (r Resolution) Explain(index int) (Origin, int, bool) {
	return explain(r.Origins, index)
}

// explain finds the origin whose stretch holds the rule at index.
func explain(origins []Origin, index int) (Origin, int, bool) {
	for _, o := range origins {
		if index >= o.Start && index < o.Start+o.Count {
			return o, index - o.Start, true
		}
	}
	return Origin{}, 0, false
}

// Resolve reads where a caller stands in one project and expands it into
// rules. An empty Resolution — not a member — is not an error: it is the
// answer every project route turns into project_not_found.
//
// The expansion is one flat rule list: every role held, built-in ones from Go
// and custom ones — the project's and its organization's — by id, then every
// additional privilege, then the organization's guardrails for this
// principal. Temporary grants arrive already filtered by their windows. There
// is no precedence between them: a forbid rule anywhere wins.
func Resolve(ctx context.Context, g Grants, project uuid.UUID, principal model.Principal) (Resolution, error) {
	standing, err := g.ProjectStanding(ctx, project, principal)
	if err != nil {
		return Resolution{}, err
	}
	res := Resolution{
		Member: standing.Member, Roles: slices.Clone(standing.Roles),
		ViaGroups: slices.Clone(standing.Groups),
	}
	if res.Roles == nil {
		res.Roles = []RoleSlug{}
	}
	if res.ViaGroups == nil {
		res.ViaGroups = []GroupRoles{}
	}
	slices.Sort(res.Roles)
	res.Rules, res.Origins = expandRoles(standing.RoleGrants, func(slug RoleSlug) (BuiltInRole, bool) {
		return BuiltInProjectRole(slug)
	})
	// An additional privilege is rules on the membership itself, and they join
	// the roles' in the same flat list. Which came from where never changes a
	// verdict, because a forbid rule always wins: a privilege can widen what a
	// role grants, and a forbid rule in either still holds.
	res.Rules, res.Origins = appendGrants(res.Rules, res.Origins, SourcePrivilege, standing.Privileges)
	// An organization's guardrails come last and only ever forbid; where in
	// the list they sit changes nothing, for the same reason.
	res.Rules, res.Origins = appendGrants(res.Rules, res.Origins, SourceGuardrail, standing.Guardrails)
	return res, nil
}

// expandRoles turns the role assignments in force into one stretch of rules
// per role, in slug order, the nearer of two roles sharing a slug first, so
// that a resolution reads the same way twice. A
// role held several ways — directly, through a group, through an
// organization — is one stretch, reported as the nearest of them: its rules
// are the same either way. A custom role is told apart by its id, because a
// project's role and its organization's may share a slug.
func expandRoles(grants []Grant, builtIn func(RoleSlug) (BuiltInRole, bool)) (Document, []Origin) {
	type held struct {
		key   string
		grant Grant
	}
	var roles []held
	for _, g := range grants {
		key := string(g.Slug)
		if g.CustomRoleID != nil {
			key = g.CustomRoleID.String()
		}
		i := slices.IndexFunc(roles, func(h held) bool { return h.key == key })
		switch {
		case i < 0:
			roles = append(roles, held{key: key, grant: g})
		case indirection(g) < indirection(roles[i].grant):
			roles[i].grant = g
		}
	}
	slices.SortFunc(roles, func(a, b held) int {
		if c := strings.Compare(string(a.grant.Slug), string(b.grant.Slug)); c != 0 {
			return c
		}
		if c := indirection(a.grant) - indirection(b.grant); c != 0 {
			return c
		}
		return strings.Compare(a.key, b.key)
	})
	var (
		rules   Document
		origins []Origin
	)
	for _, h := range roles {
		var doc Document
		switch role, ok := builtIn(h.grant.Slug); {
		case h.grant.CustomRoleID == nil && ok:
			// The built-in documents are shared and must not be modified, so
			// they are appended into a list of this resolution's own.
			doc = role.Permissions
		case h.grant.Permissions != nil:
			doc = h.grant.Permissions
		default:
			// A slug this server has no role for grants nothing, as an unknown
			// subject in a document does: a custom role that was deleted from
			// under an assignment, one that no longer belongs where it is
			// held, or a slug from a newer server.
			continue
		}
		origins = append(origins, Origin{
			Source: SourceRole, Slug: string(h.grant.Slug), Via: via(h.grant),
			Start: len(rules), Count: len(doc),
		})
		rules = append(rules, doc...)
	}
	return rules, origins
}

// appendGrants adds documents that are not roles — privileges, guardrails —
// to the flat list, each as its own stretch.
func appendGrants(rules Document, origins []Origin, source string, grants []Grant) (Document, []Origin) {
	for _, g := range grants {
		v := via(g)
		if source == SourceGuardrail {
			v = ViaGuardrailPrefix + g.Organization + "/" + string(g.Slug)
		}
		origins = append(origins, Origin{
			Source: source, Slug: string(g.Slug), Via: v,
			Start: len(rules), Count: len(g.Permissions),
		})
		rules = append(rules, g.Permissions...)
	}
	return rules, origins
}
