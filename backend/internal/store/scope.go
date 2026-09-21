package store

import (
	"github.com/hearthkey/hearthkey-backend/internal/authz"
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
// nothing, and so does the zero Scope: nothing handed down is nothing
// allowed, never everything.
type Scope struct {
	// Environment is the slug of the environment the query is pinned to. It is
	// what a rule's environment condition is compared against; see
	// secretColumns for why it is a bound value rather than a column.
	Environment string
	// EnvironmentColumn, set instead of Environment, is the column a rule's
	// environment condition is compared against: for a query that spans more
	// than one environment (secrets:overview), so the condition is judged
	// against each row's own environment rather than one bound value. Build a
	// scope like this with RuleScopeAcrossEnvironments.
	EnvironmentColumn string
	// Rules is the caller's rules for one subject and action.
	Rules *authz.Filter
}

// everything is the filter that allows every row: one allow group with no
// conditions, which is what a rule with no conditions is.
var everything = authz.Filter{Allow: []authz.Conditions{{}}}

// Unscoped selects every row of the environment a query is pinned to. It is
// not anybody's answer and no route builds one: it is the read that is
// deliberately past the caller's rules, and there are two, both of which hand
// the caller nothing they have not been judged for — reading back the folder
// they have just created, and asking whether a secret is already at an address
// before deciding whether the write creates or edits.
func Unscoped() Scope { return Scope{Rules: &everything} }

// RuleScope reads the secrets that the caller's rules for one subject and
// action allow, inside the environment named by slug. Build filter with
// authz.Reduce; a filter that allows nothing selects no rows.
func RuleScope(environment string, filter authz.Filter) Scope {
	return Scope{Environment: environment, Rules: &filter}
}

// RuleScopeAcrossEnvironments is RuleScope for a query that reads more than
// one environment of a project at once, such as secrets:overview: envColumn
// is the SQL the environment is read from in that query (typically "e.slug",
// from a join on environments) rather than a single bound slug. Scope.Allows
// still answers a question about one address of one environment, built with
// authz.SecretResource or authz.FolderResource, exactly as RuleScope's does.
func RuleScopeAcrossEnvironments(envColumn string, filter authz.Filter) Scope {
	return Scope{EnvironmentColumn: envColumn, Rules: &filter}
}

// Allows reports whether the rules behind this scope allow one resource. It is
// the same verdict the compiled predicate gives for the row that carries it,
// from the same rules, and it is what a question about one address — may this
// caller delete this key — is answered with, where there is no query to attach
// a predicate to. Build the resource with authz.SecretResource or
// authz.FolderResource, never by hand.
func (sc Scope) Allows(resource authz.Resource) bool {
	if sc.Rules == nil {
		return false
	}
	return sc.Rules.Matches(resource)
}

// predicate is the scope as a condition on the joined secret and folder.
func (sc Scope) predicate(args *[]any) string {
	return sc.predicateAt(queryColumn("f.path"), args)
}

// predicateAt is predicate with the folder path read from somewhere else: the
// path each row would have after a move, so that "may they create these where
// they are going" is asked of the destination rather than of where the rows
// are now.
func (sc Scope) predicateAt(path *scopeColumn, args *[]any) string {
	if sc.Rules == nil {
		return "FALSE"
	}
	return compileFilter(*sc.Rules, sc.secretColumns(path), args)
}

// folderPredicate is the scope as a condition on a folder row, and folderAt
// the same with the path read from somewhere else, as above.
func (sc Scope) folderPredicate(args *[]any) string {
	return sc.folderPredicateAt(queryColumn("f.path"), args)
}

func (sc Scope) folderPredicateAt(path *scopeColumn, args *[]any) string {
	if sc.Rules == nil {
		return "FALSE"
	}
	return compileFilter(*sc.Rules, sc.folderColumns(path), args)
}

// secretColumns says where a secret query carries each property a rule's
// conditions test.
//
// The environment slug is not among the columns those queries select: every
// one of them is already pinned to the single environment that
// projects.Service.Project and Service.Environment resolved, so the slug is
// carried as a bind parameter instead of joining environments on every read.
// A query that spans environments passes e.slug here instead, through
// EnvironmentColumn.
func (sc Scope) secretColumns(path *scopeColumn) scopeColumns {
	return scopeColumns{
		authz.CondEnvironment: sc.environmentColumn(),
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
		authz.CondEnvironment: sc.environmentColumn(),
		authz.CondSecretPath:  path,
	}
}

// environmentColumn is where the compiled predicate reads the environment
// from: EnvironmentColumn's column when the scope spans more than one
// environment, Environment as a bound value otherwise.
func (sc Scope) environmentColumn() *scopeColumn {
	if sc.EnvironmentColumn != "" {
		return queryColumn(sc.EnvironmentColumn)
	}
	return boundValue(sc.Environment)
}
