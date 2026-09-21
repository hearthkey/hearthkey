package authz

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// Resolving access is answering, for one caller and one project, what they may
// do there. It is one query — the memberships that caller holds of that
// project and the role assignments in force — and an expansion of the role
// slugs into the rules they stand for, which happens here because built-in
// roles are Go values rather than rows.
//
// Nothing is remembered between calls, for the reason milestone 1 read an
// identity's allow patterns on every request: a membership that is removed or
// a grant that expires takes effect on the caller's next call, with no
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
type Standing struct {
	// Member is true when the principal holds a membership of the project,
	// whatever it carries — their own, or one held by a group they are in.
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
	// slug can appear twice, held directly and through a group; its rules are
	// still read once.
	RoleGrants []Grant
	// Privileges are the additional privileges in force: a rule list attached
	// to the membership itself rather than to a role, so that a one-off grant
	// needs no one-off role. They are the union of the direct membership's and
	// every group's, as the roles are. An expired one is not here, because the
	// query that read it filtered by its window.
	Privileges []Grant
}

// Grant is one thing a membership carries in force right now: a role
// assignment or an additional privilege.
type Grant struct {
	// Slug is the role's slug — a built-in one, or a custom role's own — or the
	// privilege's slug on its membership.
	Slug RoleSlug
	// Group is the slug of the group whose membership carries it, empty when
	// the principal's own membership does.
	Group string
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
// that group's membership of the project carries.
type GroupRoles struct {
	Slug  string
	Roles []RoleSlug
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

// Origin is one role or privilege and the stretch of Rules it contributed.
type Origin struct {
	// Source is SourceRole or SourcePrivilege.
	Source string
	// Slug is the role's or the privilege's slug.
	Slug string
	// Via is ViaDirect, or "group:" and the slug of the group the grant came
	// through.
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
	// ViaDirect is a grant the principal's own membership carries.
	ViaDirect = "direct"
	// ViaGroupPrefix and a group's slug is a grant that group's membership
	// carries.
	ViaGroupPrefix = "group:"
)

// via is how a grant is reported: directly, or through the group that carries
// it.
func via(group string) string {
	if group == "" {
		return ViaDirect
	}
	return ViaGroupPrefix + group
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
	for _, o := range r.Origins {
		if index >= o.Start && index < o.Start+o.Count {
			return o, index - o.Start, true
		}
	}
	return Origin{}, 0, false
}

// Resolve reads where a caller stands in one project and expands it into
// rules. An empty Resolution — not a member — is not an error: it is the
// answer every project route turns into project_not_found.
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
	// One stretch of rules per role, in slug order, so that a resolution reads
	// the same way twice. A role held both directly and through a group is one
	// stretch, reported as the direct one: its rules are the same either way.
	for _, slug := range res.Roles {
		grant, ok := roleGrant(standing.RoleGrants, slug)
		if !ok {
			continue
		}
		var rules Document
		switch role, builtIn := BuiltInProjectRole(slug); {
		case builtIn:
			// The built-in documents are shared and must not be modified, so
			// they are appended into a list of this resolution's own.
			rules = role.Permissions
		case grant.Permissions != nil:
			rules = grant.Permissions
		default:
			// A slug this server has no role for grants nothing, as an unknown
			// subject in a document does: a custom role that was deleted from
			// under an assignment, or a slug from a newer server.
			continue
		}
		res.Origins = append(res.Origins, Origin{
			Source: SourceRole, Slug: string(slug), Via: via(grant.Group),
			Start: len(res.Rules), Count: len(rules),
		})
		res.Rules = append(res.Rules, rules...)
	}
	// An additional privilege is rules on the membership itself, and they join
	// the roles' in the same flat list. Which came from where never changes a
	// verdict, because a forbid rule always wins: a privilege can widen what a
	// role grants, and a forbid rule in either still holds.
	for _, p := range standing.Privileges {
		res.Origins = append(res.Origins, Origin{
			Source: SourcePrivilege, Slug: string(p.Slug), Via: via(p.Group),
			Start: len(res.Rules), Count: len(p.Permissions),
		})
		res.Rules = append(res.Rules, p.Permissions...)
	}
	return res, nil
}

// roleGrant picks the assignment a slug's rules are read from: the principal's
// own where they hold it themselves, otherwise the first group's. Both carry
// the same rules, so this decides only what the explainer reports.
func roleGrant(grants []Grant, slug RoleSlug) (Grant, bool) {
	var found Grant
	ok := false
	for _, g := range grants {
		if g.Slug != slug {
			continue
		}
		if !ok || (found.Group != "" && g.Group == "") {
			found, ok = g, true
		}
	}
	return found, ok
}
