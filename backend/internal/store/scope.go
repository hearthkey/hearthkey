package store

import (
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// Scope is what a caller may see. It becomes a condition in the WHERE clause
// of every read, so a row the caller may not see is never fetched, and it is
// the only thing a store query knows about permissions: which rules a caller
// holds is resolved before the query and reduced by authz.Reduce.
//
// Rules is the form the permission engine produces: the caller's rules for one
// subject and one action, as the condition groups that allow and the groups
// that forbid. predicate.go compiles them into a condition over the
// environment slug, the folder path and the key. An empty filter allows
// nothing, which is why this is a pointer: nil means no rules were handed
// down, not that they were empty.
//
// All and Patterns are milestone 1's form, an identity's allow patterns
// matched against the whole address. They stay only so the callers that still
// hand them down compile; TB-11 removes them together with allow patterns.
type Scope struct {
	All      bool
	Patterns model.AllowPatterns

	// Environment is the slug of the environment the query is pinned to. It is
	// what a rule's environment condition is compared against; see
	// secretColumns for why it is a bound value rather than a column.
	Environment string
	// Rules is the caller's rules for one subject and action, or nil for the
	// allow-pattern form above.
	Rules *authz.Filter
}

// UserScope reads every secret.
var UserScope = Scope{All: true}

// IdentityScope reads the secrets whose address matches patterns.
func IdentityScope(patterns model.AllowPatterns) Scope { return Scope{Patterns: patterns} }

// RuleScope reads the secrets that the caller's rules for one subject and
// action allow, inside the environment named by slug. Build filter with
// authz.Reduce; a filter that allows nothing selects no rows.
func RuleScope(environment string, filter authz.Filter) Scope {
	return Scope{Environment: environment, Rules: &filter}
}

// predicate is the scope as a condition on the joined secret and folder. In
// the allow-pattern form a pattern is matched against the whole address,
// folder path included, which is how it was written when a key carried its
// path.
func (sc Scope) predicate(args *[]any) string {
	if sc.Rules != nil {
		return compileFilter(*sc.Rules, sc.secretColumns(), args)
	}
	if sc.All {
		return "TRUE"
	}
	return keyMatchesAny(addressExpr("f.path", "s.key"), sc.Patterns, args)
}

// secretColumns says where a secret query carries each property a rule's
// conditions test.
//
// The environment slug is not among the columns those queries select: every
// one of them is already pinned to the single environment that
// projects.Service.Locate resolved, so the slug is carried as a bind parameter
// instead of joining environments on every read. A query that spans
// environments passes e.slug here instead.
func (sc Scope) secretColumns() scopeColumns {
	return scopeColumns{
		authz.CondEnvironment: boundValue(sc.Environment),
		authz.CondSecretPath:  queryColumn("f.path"),
		authz.CondSecretName:  queryColumn("s.key"),
	}
}
