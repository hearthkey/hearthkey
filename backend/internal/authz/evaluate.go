package authz

import (
	"slices"

	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// Resource is the thing an action is attempted on, as the properties a rule's
// conditions test. A condition on a property the resource does not carry
// never holds, so the caller supplies every key the subject takes: an allow
// rule then grants nothing, and, which matters more, a forbid rule fails to
// forbid what it was written to forbid. Build one with SecretResource or
// FolderResource rather than by hand; subjects that take no conditions take
// no resource at all.
type Resource map[ConditionKey]string

// SecretResource is one secret: the environment it is in, the path of the
// folder holding it, and its key.
func SecretResource(environment, secretPath, secretName string) Resource {
	return Resource{CondEnvironment: environment, CondSecretPath: secretPath, CondSecretName: secretName}
}

// SecretsAtResource is the secrets of one folder in one environment before
// any key is named: what "may they describe anything here" asks. A rule
// narrowed by secretName holds for no key in particular, so it does not
// match, exactly as it does not match a folder.
func SecretsAtResource(environment, secretPath string) Resource {
	return Resource{CondEnvironment: environment, CondSecretPath: secretPath}
}

// FolderResource is one folder: its own path. A folder belongs to the
// project, not to an environment, so there is no environment to name.
func FolderResource(secretPath string) Resource {
	return Resource{CondSecretPath: secretPath}
}

// Effect is what a matching rule does.
type Effect string

// A rule either allows or forbids.
const (
	EffectAllow  Effect = "allow"
	EffectForbid Effect = "forbid"
)

// Reason says why a decision came out the way it did, in the words the API
// answers with.
type Reason string

// The three outcomes.
const (
	// ReasonAllowed is an allow rule matched and no forbid rule did.
	ReasonAllowed Reason = "allowed"
	// ReasonForbidden is a forbid rule matched, whatever else did.
	ReasonForbidden Reason = "forbidden"
	// ReasonNoRule is nothing matched at all.
	ReasonNoRule Reason = "no_rule"
)

// Match is one rule that applied to the question asked.
type Match struct {
	// Index is where the rule sat in the list handed to Decide. The caller
	// that flattened the roles and privileges into that list is the one that
	// can say which of them the rule came from.
	Index int
	// Effect is allow or forbid.
	Effect Effect
	// Rule is the rule itself.
	Rule Rule
}

// Decision is a verdict with the rules behind it, for the explainer that
// answers why someone can or cannot do something.
type Decision struct {
	Allowed bool
	Reason  Reason
	Matched []Match
}

// Allowed reports whether rules allow action on subject for resource: at
// least one allow rule matches and no forbid rule does. The order of the
// rules never changes the answer. An unknown subject or action allows
// nothing, however many rules name it.
func Allowed(rules Document, subject Subject, action Action, resource Resource) bool {
	if !KnownSubject(subject) || !KnownAction(subject, action) {
		return false
	}
	return allows(rules, subject, action, resource)
}

// allows is the verdict itself, once the subject table of the scope being
// asked about has said the question is one it has: at least one allow rule
// matches and no forbid rule does, whatever their order.
func allows(rules Document, subject Subject, action Action, resource Resource) bool {
	allowed := false
	for _, r := range rules {
		if !applies(r, subject, action, resource) {
			continue
		}
		if r.Inverted {
			return false
		}
		allowed = true
	}
	return allowed
}

// Decide answers the same question and says which rules produced the answer.
func Decide(rules Document, subject Subject, action Action, resource Resource) Decision {
	if !KnownSubject(subject) || !KnownAction(subject, action) {
		return Decision{Reason: ReasonNoRule}
	}
	return decide(rules, subject, action, resource)
}

// decide is Decide once the subject table of the scope being asked about has
// said the question is one it has.
func decide(rules Document, subject Subject, action Action, resource Resource) Decision {
	d := Decision{Reason: ReasonNoRule}
	var allowed, forbidden bool
	for i, r := range rules {
		if !applies(r, subject, action, resource) {
			continue
		}
		effect := EffectAllow
		if r.Inverted {
			effect, forbidden = EffectForbid, true
		} else {
			allowed = true
		}
		d.Matched = append(d.Matched, Match{Index: i, Effect: effect, Rule: r})
	}
	switch {
	case forbidden:
		d.Reason = ReasonForbidden
	case allowed:
		d.Allowed, d.Reason = true, ReasonAllowed
	}
	return d
}

// applies reports whether one rule speaks to this question at all.
func applies(r Rule, subject Subject, action Action, resource Resource) bool {
	return r.Subject == subject && slices.Contains(r.Action, action) && r.Conditions.Hold(resource)
}

// Hold reports whether every condition holds for resource. A rule with no
// conditions holds for every resource of its subject.
func (c Conditions) Hold(resource Resource) bool {
	for key, cond := range c {
		value, ok := resource[key]
		if !ok || !cond.holds(value) {
			return false
		}
	}
	return true
}

// holds reports whether every operator present holds for value.
func (c Condition) holds(value string) bool {
	switch {
	case c.Eq != nil && value != *c.Eq:
		return false
	case c.Neq != nil && value == *c.Neq:
		return false
	case c.In != nil && !slices.Contains(c.In, value):
		return false
	case c.Glob != nil && !model.MatchGlob(*c.Glob, value):
		return false
	}
	return true
}

// Filter is a rule list reduced to one subject and one action: the condition
// groups that allow and the condition groups that forbid. It is what the SQL
// compiler turns into a predicate over the environment slug, the folder path
// and the key, so that access filtering is part of the query rather than a
// pass over its rows.
type Filter struct {
	// Allow has one group per allow rule that applies. A resource is allowed
	// when any group holds; a group with no conditions holds for every
	// resource. No groups at all allow nothing.
	Allow []Conditions
	// Forbid has one group per forbid rule that applies. A resource is
	// refused when any group holds, whatever Allow says.
	Forbid []Conditions
}

// Reduce reduces a rule list to one subject and action. An unknown subject or
// action reduces to nothing, which allows nothing.
func Reduce(rules Document, subject Subject, action Action) Filter {
	var f Filter
	if !KnownSubject(subject) || !KnownAction(subject, action) {
		return f
	}
	for _, r := range rules {
		if r.Subject != subject || !slices.Contains(r.Action, action) {
			continue
		}
		if r.Inverted {
			f.Forbid = append(f.Forbid, r.Conditions)
		} else {
			f.Allow = append(f.Allow, r.Conditions)
		}
	}
	return f
}

// Matches reports whether the filter allows resource. It is the same verdict
// as Allowed, from the same rules, and a test runs both over the same table.
func (f Filter) Matches(resource Resource) bool {
	for _, c := range f.Forbid {
		if c.Hold(resource) {
			return false
		}
	}
	for _, c := range f.Allow {
		if c.Hold(resource) {
			return true
		}
	}
	return false
}

// AllowsNothing reports whether the filter refuses every resource, so a query
// can answer without running: nothing allows, or something forbids without
// conditions.
func (f Filter) AllowsNothing() bool {
	if len(f.Allow) == 0 {
		return true
	}
	for _, c := range f.Forbid {
		if len(c) == 0 {
			return true
		}
	}
	return false
}
