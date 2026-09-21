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
// matched against the whole address. Nothing builds a pattern scope any more —
// an identity's access is its memberships — and UserScope is left for the one
// read that is deliberately past the caller's rules, comparing the value a
// write is about to replace. TB-11 removes the pattern half with the column.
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

// Allows reports whether the rules behind this scope allow one resource. It is
// the same verdict the compiled predicate gives for the row that carries it,
// from the same rules, and it is what a question about one address — may this
// caller delete this key — is answered with, where there is no query to attach
// a predicate to. Build the resource with authz.SecretResource or
// authz.FolderResource, never by hand.
func (sc Scope) Allows(resource authz.Resource) bool {
	if sc.Rules == nil {
		// Milestone 1's form, which no route builds any more: an allow-pattern
		// scope says nothing about anything but a whole address.
		return sc.All
	}
	return sc.Rules.Matches(resource)
}

// predicate is the scope as a condition on the joined secret and folder. In
// the allow-pattern form a pattern is matched against the whole address,
// folder path included, which is how it was written when a key carried its
// path.
func (sc Scope) predicate(args *[]any) string {
	return sc.predicateAt(queryColumn("f.path"), args)
}

// predicateAt is predicate with the folder path read from somewhere else: the
// path each row would have after a move, so that "may they create these where
// they are going" is asked of the destination rather than of where the rows
// are now.
func (sc Scope) predicateAt(path *scopeColumn, args *[]any) string {
	if sc.Rules != nil {
		return compileFilter(*sc.Rules, sc.secretColumns(path), args)
	}
	if sc.All {
		return "TRUE"
	}
	return keyMatchesAny(addressExpr(path.reference(args), "s.key"), sc.Patterns, args)
}

// folderPredicate is the scope as a condition on a folder row, and folderAt
// the same with the path read from somewhere else, as above.
func (sc Scope) folderPredicate(args *[]any) string {
	return sc.folderPredicateAt(queryColumn("f.path"), args)
}

func (sc Scope) folderPredicateAt(path *scopeColumn, args *[]any) string {
	if sc.Rules != nil {
		return compileFilter(*sc.Rules, sc.folderColumns(path), args)
	}
	if sc.All {
		return "TRUE"
	}
	// Allow patterns were matched against a secret's address and say nothing
	// about a folder, so the milestone 1 form selects no folder at all. No
	// route builds one for a folder query; TB-11 removes the form entirely.
	return "FALSE"
}

// secretColumns says where a secret query carries each property a rule's
// conditions test.
//
// The environment slug is not among the columns those queries select: every
// one of them is already pinned to the single environment that
// projects.Service.Locate resolved, so the slug is carried as a bind parameter
// instead of joining environments on every read. A query that spans
// environments passes e.slug here instead.
func (sc Scope) secretColumns(path *scopeColumn) scopeColumns {
	return scopeColumns{
		authz.CondEnvironment: boundValue(sc.Environment),
		authz.CondSecretPath:  path,
		authz.CondSecretName:  queryColumn("s.key"),
	}
}

// folderColumns says the same for a folder query. A folder has no key, so
// secretName is absent: a rule narrowed by it holds for no folder at all,
// which is what leaving the key out of the map says, in the query and in
// authz.FolderResource alike.
func (sc Scope) folderColumns(path *scopeColumn) scopeColumns {
	return scopeColumns{
		authz.CondEnvironment: boundValue(sc.Environment),
		authz.CondSecretPath:  path,
	}
}
