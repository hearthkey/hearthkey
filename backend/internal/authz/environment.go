package authz

import "slices"

// A rule names an environment by its slug, which is how Infisical's documents
// read and why an imported role works unchanged. The cost is that renaming a
// slug would silently change what the rules match, so the rename asks first:
// these two functions are what it asks with. They are here because this is the
// only package that reads a rule — nothing else opens a document, not even to
// count.
//
// Only a condition on a known subject is read. A rule on a subject this server
// does not have keeps its conditions as the bytes they arrived as and matches
// nothing, so renaming cannot change what it grants.

// NamesEnvironment reports whether any rule of the document narrows itself to
// this environment slug: by equality, by inequality, by being one of a list, or
// by a glob that is the slug itself.
func NamesEnvironment(d Document, slug string) bool {
	for _, r := range d {
		if namesEnvironment(r.Conditions[CondEnvironment], slug) {
			return true
		}
	}
	return false
}

// RewriteEnvironment returns the document with every mention of the old slug
// replaced by the new one, and whether anything changed. The document it
// returns is a new one: the rules it did not touch are shared, which is safe
// because a rule is only ever read.
func RewriteEnvironment(d Document, from, to string) (Document, bool) {
	if !NamesEnvironment(d, from) {
		return d, false
	}
	out := slices.Clone(d)
	for i, r := range out {
		cond, ok := r.Conditions[CondEnvironment]
		if !ok || !namesEnvironment(cond, from) {
			continue
		}
		// The conditions map is rebuilt rather than written through, because
		// the rules of one document may be shared with another copy of it.
		conditions := make(Conditions, len(r.Conditions))
		for key, c := range r.Conditions {
			conditions[key] = c
		}
		conditions[CondEnvironment] = rewriteCondition(cond, from, to)
		out[i].Conditions = conditions
	}
	return out, true
}

// namesEnvironment reports whether one condition mentions the slug.
func namesEnvironment(c Condition, slug string) bool {
	switch {
	case c.Eq != nil && *c.Eq == slug:
		return true
	case c.Neq != nil && *c.Neq == slug:
		return true
	case slices.Contains(c.In, slug):
		return true
	case c.Glob != nil && *c.Glob == slug:
		return true
	}
	return false
}

// rewriteCondition replaces the old slug wherever this condition names it,
// keeping the shape it was written in — a bare string stays bare.
func rewriteCondition(c Condition, from, to string) Condition {
	out := c
	if c.Eq != nil && *c.Eq == from {
		value := to
		out.Eq = &value
	}
	if c.Neq != nil && *c.Neq == from {
		value := to
		out.Neq = &value
	}
	if c.Glob != nil && *c.Glob == from {
		value := to
		out.Glob = &value
	}
	if slices.Contains(c.In, from) {
		list := slices.Clone(c.In)
		for i, v := range list {
			if v == from {
				list[i] = to
			}
		}
		out.In = list
	}
	return out
}
