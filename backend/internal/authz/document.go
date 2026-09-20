// Package authz is Hearthkey's access control: the permission document a role
// carries, the built-in roles, and the evaluator that answers whether an
// action on a resource is allowed. It is the only place a rule is read, so
// services and handlers ask it a question instead of inspecting roles
// themselves. It knows nothing about HTTP, the database or memberships.
//
// A document is Infisical's permission document, which is the rule format of
// the CASL library: a list of rules, each saying that on one subject these
// actions are allowed, or forbidden when the rule is inverted, optionally
// only where its conditions hold. Two things differ from CASL on purpose. A
// forbid rule always wins, so the order of the rules never changes a verdict,
// which matters because a caller's rules are the concatenation of every role,
// group role and privilege they hold. And a subject or action this server
// does not know is kept on write and ignored on evaluation, so a document
// imported from Infisical round-trips and starts meaning more as features
// arrive; an unknown condition key or operator is refused instead, because
// ignoring one would silently widen the rule it was written to narrow.
package authz

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
)

// ErrPermissionsInvalid is returned for a document outside the grammar. Its
// params name the rule at fault as "index" and what is wrong with it as
// "reason"; neither the message nor the params carry any of the document.
var ErrPermissionsInvalid = apierr.New("permissions_invalid", "the permissions document is not valid")

// InvalidReason is the "reason" param of ErrPermissionsInvalid: the short
// name of what is wrong with a rule, for a client to word in its own language.
type InvalidReason string

// What a document can be wrong about. Nothing here names a rule's contents:
// a client shows the rule it sent at the index in params.
const (
	// InvalidNotAnArray is a document that is not a JSON array of rules.
	InvalidNotAnArray InvalidReason = "not_an_array"
	// InvalidNotAnObject is a rule that is not a JSON object.
	InvalidNotAnObject InvalidReason = "not_an_object"
	// InvalidSubject is a missing, empty or non-string subject.
	InvalidSubject InvalidReason = "subject_invalid"
	// InvalidAction is a missing or empty action, or one that is neither a
	// string nor a list of non-empty strings.
	InvalidAction InvalidReason = "action_invalid"
	// InvalidInverted is an inverted that is not a boolean.
	InvalidInverted InvalidReason = "inverted_invalid"
	// InvalidUnknownField is a key on a rule other than subject, action,
	// inverted and conditions. Ignoring one could widen the rule.
	InvalidUnknownField InvalidReason = "unknown_field"
	// InvalidConditions is a conditions that is not a JSON object.
	InvalidConditions InvalidReason = "conditions_invalid"
	// InvalidCondition is a condition that is neither a bare string nor an
	// object of operators.
	InvalidCondition InvalidReason = "condition_invalid"
	// InvalidUnknownCondition is a condition key this subject does not take.
	InvalidUnknownCondition InvalidReason = "unknown_condition"
	// InvalidUnknownOperator is an operator outside $eq, $neq, $in and $glob.
	InvalidUnknownOperator InvalidReason = "unknown_operator"
	// InvalidValueNotString is an operator value that is not a string, or an
	// $in that is not a list of strings.
	InvalidValueNotString InvalidReason = "value_not_string"
)

// invalid returns the error naming the rule at index and what is wrong.
func invalid(index int, reason InvalidReason) error {
	return ErrPermissionsInvalid.With(map[string]any{"index": index, "reason": string(reason)})
}

// ruleError carries a reason up from the rule that could not be parsed, so
// the document can label it with that rule's index.
type ruleError struct{ reason InvalidReason }

func (e ruleError) Error() string { return "invalid rule: " + string(e.reason) }

// Operator is one test inside a condition.
type Operator string

// The four operators. A bare string means OpEq, which is how most documents
// are written.
const (
	OpEq   Operator = "$eq"
	OpNeq  Operator = "$neq"
	OpIn   Operator = "$in"
	OpGlob Operator = "$glob"
)

// operators is also the order they are written back in.
var operators = []Operator{OpEq, OpNeq, OpIn, OpGlob}

// Operators lists the operators a condition may use.
func Operators() []Operator { return slices.Clone(operators) }

// Document is a permission document: the rule list of a role or of an
// additional privilege. It is stored as JSON and always read and written
// whole, so nothing queries inside it.
//
// Decode into a Document rather than into a []Rule: both refuse the same
// documents, but only this one can say which rule was at fault.
type Document []Rule

// Rule is one entry of a document: on Subject, Action is allowed, or
// forbidden when Inverted, where Conditions hold.
type Rule struct {
	// Subject is the kind of thing the rule is about. A subject this server
	// does not know is kept and matches nothing.
	Subject Subject
	// Action lists what the rule allows or forbids. Actions this server does
	// not know are kept and match nothing.
	Action []Action
	// Inverted makes the rule forbid instead of allow. A forbid always wins.
	Inverted bool
	// Conditions narrows the rule to the resources it holds for. All of them
	// must hold; no conditions means every resource of the subject.
	Conditions Conditions

	// bareAction records that action arrived as one string rather than a
	// list, so the document is written back in the shape it came in.
	bareAction bool
	// rawConditions keeps the conditions of a rule on an unknown subject
	// exactly as they arrived. They are never evaluated, because the rule
	// matches nothing, and they are never validated, because this server has
	// no table saying what such a subject may be narrowed by.
	rawConditions json.RawMessage
}

// Conditions is what a rule asserts about the resource, one entry per
// property. All of them must hold.
type Conditions map[ConditionKey]Condition

// Condition is the set of tests on one property. Every operator present must
// hold, so {"$neq": "prod", "$glob": "*-eu"} means both.
type Condition struct {
	// Eq holds when the property equals it. A bare string in the document is
	// this operator.
	Eq *string
	// Neq holds when the property differs from it.
	Neq *string
	// In holds when the property is one of these. An empty list holds for
	// nothing.
	In []string
	// Glob holds when the property matches this glob (model.MatchGlob).
	Glob *string

	// bare records that the condition arrived as a bare string, so it is
	// written back as one.
	bare bool
}

// conditionOrder is the order conditions are read out in: the environment
// first, because that is how the rows are reached.
var conditionOrder = []ConditionKey{CondEnvironment, CondSecretPath, CondSecretName}

// Keys returns the condition keys this group carries, in a fixed order, so
// that what is built from them — a SQL predicate, an explanation — comes out
// the same way every time rather than in Go's map order.
func (c Conditions) Keys() []ConditionKey {
	out := make([]ConditionKey, 0, len(c))
	for _, key := range conditionOrder {
		if _, ok := c[key]; ok {
			out = append(out, key)
		}
	}
	// A key outside the order above cannot come from a parsed document, but
	// one built in Go could; keep it rather than lose it.
	for _, key := range slices.Sorted(maps.Keys(c)) {
		if !slices.Contains(conditionOrder, key) {
			out = append(out, key)
		}
	}
	return out
}

// UnmarshalJSON parses a document, naming the rule at fault when one is.
func (d *Document) UnmarshalJSON(b []byte) error {
	var raw []json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return ErrPermissionsInvalid.With(map[string]any{"reason": string(InvalidNotAnArray)})
	}
	out := make(Document, 0, len(raw))
	for i, elem := range raw {
		var r Rule
		if err := json.Unmarshal(elem, &r); err != nil {
			var re ruleError
			if errors.As(err, &re) {
				return invalid(i, re.reason)
			}
			return invalid(i, InvalidNotAnObject)
		}
		out = append(out, r)
	}
	*d = out
	return nil
}

// ruleFields are the keys a rule may carry. Anything else is refused rather
// than ignored: CASL's own extra keys narrow a rule, so dropping one would
// grant more than the document says.
var ruleFields = []string{"subject", "action", "inverted", "conditions"}

// UnmarshalJSON parses one rule. Errors are ruleError, which the document
// turns into ErrPermissionsInvalid with the rule's index.
func (r *Rule) UnmarshalJSON(b []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(b, &fields); err != nil || fields == nil {
		return ruleError{InvalidNotAnObject}
	}
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		if !slices.Contains(ruleFields, name) {
			return ruleError{InvalidUnknownField}
		}
	}
	*r = Rule{}

	raw, ok := fields["subject"]
	if !ok {
		return ruleError{InvalidSubject}
	}
	var subject string
	if err := json.Unmarshal(raw, &subject); err != nil || subject == "" {
		return ruleError{InvalidSubject}
	}
	r.Subject = Subject(subject)

	if raw, ok = fields["action"]; !ok {
		return ruleError{InvalidAction}
	}
	actions, bare, err := parseAction(raw)
	if err != nil {
		return err
	}
	r.Action, r.bareAction = actions, bare

	if raw, ok = fields["inverted"]; ok {
		if err := json.Unmarshal(raw, &r.Inverted); err != nil {
			return ruleError{InvalidInverted}
		}
	}

	raw, ok = fields["conditions"]
	if !ok || string(raw) == "null" {
		return nil
	}
	if !KnownSubject(r.Subject) {
		var kept map[string]json.RawMessage
		if err := json.Unmarshal(raw, &kept); err != nil || kept == nil {
			return ruleError{InvalidConditions}
		}
		r.rawConditions = slices.Clone(raw)
		return nil
	}
	conditions, err := parseConditions(raw, r.Subject)
	if err != nil {
		return err
	}
	r.Conditions = conditions
	return nil
}

// parseAction accepts a list of actions or the single string CASL also
// allows, and says which shape it was.
func parseAction(raw json.RawMessage) ([]Action, bool, error) {
	var one string
	if err := json.Unmarshal(raw, &one); err == nil {
		if one == "" {
			return nil, false, ruleError{InvalidAction}
		}
		return []Action{Action(one)}, true, nil
	}
	var many []string
	if err := json.Unmarshal(raw, &many); err != nil || len(many) == 0 {
		return nil, false, ruleError{InvalidAction}
	}
	actions := make([]Action, 0, len(many))
	for _, a := range many {
		if a == "" {
			return nil, false, ruleError{InvalidAction}
		}
		actions = append(actions, Action(a))
	}
	return actions, false, nil
}

// parseConditions parses the conditions of a known subject, refusing a key
// that subject does not take.
func parseConditions(raw json.RawMessage, subject Subject) (Conditions, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return nil, ruleError{InvalidConditions}
	}
	allowed := conditionKeys(subject)
	out := make(Conditions, len(fields))
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		key := ConditionKey(name)
		if !slices.Contains(allowed, key) {
			return nil, ruleError{InvalidUnknownCondition}
		}
		var c Condition
		if err := c.parse(fields[name]); err != nil {
			return nil, err
		}
		out[key] = c
	}
	return out, nil
}

// parse reads one condition: a bare string, or an object of operators.
func (c *Condition) parse(raw json.RawMessage) error {
	*c = Condition{}
	if len(raw) > 0 && raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return ruleError{InvalidCondition}
		}
		c.Eq, c.bare = &s, true
		return nil
	}
	var ops map[string]json.RawMessage
	if err := json.Unmarshal(raw, &ops); err != nil || ops == nil {
		return ruleError{InvalidCondition}
	}
	for _, name := range slices.Sorted(maps.Keys(ops)) {
		value := ops[name]
		switch Operator(name) {
		case OpEq:
			s, err := parseOperand(value)
			if err != nil {
				return err
			}
			c.Eq = &s
		case OpNeq:
			s, err := parseOperand(value)
			if err != nil {
				return err
			}
			c.Neq = &s
		case OpGlob:
			s, err := parseOperand(value)
			if err != nil {
				return err
			}
			c.Glob = &s
		case OpIn:
			var list []string
			if err := json.Unmarshal(value, &list); err != nil {
				return ruleError{InvalidValueNotString}
			}
			if list == nil {
				list = []string{}
			}
			c.In = list
		default:
			return ruleError{InvalidUnknownOperator}
		}
	}
	return nil
}

// parseOperand reads the string an operator compares against.
func parseOperand(raw json.RawMessage) (string, error) {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", ruleError{InvalidValueNotString}
	}
	return s, nil
}

// MarshalJSON writes a rule in the shape it arrived in: a bare-string action
// stays bare, the conditions of an unknown subject are the bytes that came
// in, and inverted is always written, as the API contract has it.
func (r Rule) MarshalJSON() ([]byte, error) {
	out := struct {
		Subject    Subject         `json:"subject"`
		Action     any             `json:"action"`
		Inverted   bool            `json:"inverted"`
		Conditions json.RawMessage `json:"conditions,omitempty"`
	}{Subject: r.Subject, Inverted: r.Inverted}
	if r.bareAction && len(r.Action) == 1 {
		out.Action = r.Action[0]
	} else {
		out.Action = r.Action
	}
	switch {
	case r.rawConditions != nil:
		out.Conditions = r.rawConditions
	case r.Conditions != nil:
		b, err := json.Marshal(r.Conditions)
		if err != nil {
			return nil, err
		}
		out.Conditions = b
	}
	return json.Marshal(out)
}

// MarshalJSON writes a condition as the bare string it came in as, or as an
// object with its operators in a fixed order.
func (c Condition) MarshalJSON() ([]byte, error) {
	if c.bare && c.Eq != nil && c.Neq == nil && c.In == nil && c.Glob == nil {
		return json.Marshal(*c.Eq)
	}
	// $in is a pointer so that an empty list is written as one rather than
	// dropped, which would turn a condition that holds for nothing into a
	// condition that holds for everything.
	var in *[]string
	if c.In != nil {
		list := c.In
		in = &list
	}
	return json.Marshal(struct {
		Eq   *string   `json:"$eq,omitempty"`
		Neq  *string   `json:"$neq,omitempty"`
		In   *[]string `json:"$in,omitempty"`
		Glob *string   `json:"$glob,omitempty"`
	}{Eq: c.Eq, Neq: c.Neq, In: in, Glob: c.Glob})
}

// Validate checks a document built in Go the way parsing checks one that
// arrived as JSON. Unknown subjects and actions pass: they are kept and
// grant nothing.
func (d Document) Validate() error {
	for i, r := range d {
		if reason := r.validate(); reason != "" {
			return invalid(i, reason)
		}
	}
	return nil
}

// validate returns what is wrong with a rule, or the empty reason.
func (r Rule) validate() InvalidReason {
	if r.Subject == "" {
		return InvalidSubject
	}
	if len(r.Action) == 0 {
		return InvalidAction
	}
	if slices.Contains(r.Action, "") {
		return InvalidAction
	}
	if !KnownSubject(r.Subject) {
		return ""
	}
	allowed := conditionKeys(r.Subject)
	for _, key := range slices.Sorted(maps.Keys(r.Conditions)) {
		if !slices.Contains(allowed, key) {
			return InvalidUnknownCondition
		}
	}
	return ""
}
