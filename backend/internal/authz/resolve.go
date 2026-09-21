package authz

import (
	"context"
	"slices"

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
	// project, which roles the assignments in force right now carry, and the
	// documents of the additional privileges in force on it. Membership is a
	// separate answer because a membership carrying nothing is a member who
	// may do nothing, not a stranger.
	ProjectStanding(ctx context.Context, project uuid.UUID, principal model.Principal) (Standing, error)
}

// Standing is storage's answer: whether there is a membership at all, the role
// slugs its live assignments name, and the documents its live additional
// privileges carry. Groups join it in TB-13 and custom roles in TB-12; both
// arrive as more slugs, so nothing above this changes.
type Standing struct {
	// Member is true when the principal holds a membership of the project,
	// whatever it carries.
	Member bool
	// Roles are the slugs of the assignments in force, in no particular order.
	Roles []RoleSlug
	// Privileges are the documents of the additional privileges in force: a
	// rule list attached to the membership itself rather than to a role, so
	// that a one-off grant needs no one-off role. An expired one is not here,
	// because the query that read it filtered by its window.
	Privileges []Document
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
}

// Resolve reads where a caller stands in one project and expands it into
// rules. An empty Resolution — not a member — is not an error: it is the
// answer every project route turns into project_not_found.
func Resolve(ctx context.Context, g Grants, project uuid.UUID, principal model.Principal) (Resolution, error) {
	standing, err := g.ProjectStanding(ctx, project, principal)
	if err != nil {
		return Resolution{}, err
	}
	res := Resolution{Member: standing.Member, Roles: slices.Clone(standing.Roles)}
	if res.Roles == nil {
		res.Roles = []RoleSlug{}
	}
	slices.Sort(res.Roles)
	for _, slug := range res.Roles {
		role, ok := BuiltInProjectRole(slug)
		if !ok {
			// A slug this server has no role for grants nothing, as an unknown
			// subject in a document does. Custom roles arrive in TB-12 and are
			// loaded beside these.
			continue
		}
		// The built-in documents are shared and must not be modified, so they
		// are appended into a list of this resolution's own.
		res.Rules = append(res.Rules, role.Permissions...)
	}
	// An additional privilege is rules on the membership itself, and they join
	// the roles' in the same flat list. Which came from where never changes a
	// verdict, because a forbid rule always wins: a privilege can widen what a
	// role grants, and a forbid rule in either still holds.
	for _, d := range standing.Privileges {
		res.Rules = append(res.Rules, d...)
	}
	return res, nil
}
