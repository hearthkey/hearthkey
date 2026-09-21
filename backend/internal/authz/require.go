package authz

import "slices"

// What a handler asks a resolution. There are two kinds of question: one about
// a thing it holds — may this caller edit this folder — which is answered here
// in Go, and one about rows it has not read yet — which secrets may they see —
// which is answered as a Filter the store compiles into the query. Both read
// the same rules, and one table-driven test runs both over the same documents.

// Allowed reports whether the caller's rules allow this action on this
// resource. Build the resource with SecretResource or FolderResource: a
// condition on a key the question does not carry never holds, so a resource
// missing one makes a forbid rule fail to forbid.
func (r Resolution) Allowed(subject Subject, action Action, resource Resource) bool {
	return Allowed(r.Rules, subject, action, resource)
}

// Require is Allowed as a refusal: nil when the caller may, and
// ErrPermissionDenied naming the subject and the action when they may not.
// It is what a handler calls before doing something, so that nothing in the
// services below has to read a rule.
func (r Resolution) Require(subject Subject, action Action, resource Resource) error {
	if !r.Allowed(subject, action, resource) {
		return Denied(subject, action)
	}
	return nil
}

// Filter reduces the caller's rules to one subject and one action, which is
// what the store compiles into the predicate that selects the rows they may
// see. A caller with no rule for the pair gets a filter that allows nothing,
// and a query built from it fetches no row rather than fetching rows and
// dropping them.
func (r Resolution) Filter(subject Subject, action Action) Filter {
	return Reduce(r.Rules, subject, action)
}

// HasRole reports whether the caller holds this role slug here. It is for
// answering "who is an administrator of this project", never for deciding
// whether something is allowed: that is what the rules are for.
func (r Resolution) HasRole(slug RoleSlug) bool { return slices.Contains(r.Roles, slug) }
