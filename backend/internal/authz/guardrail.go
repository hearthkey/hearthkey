package authz

import "github.com/hearthkey/hearthkey-backend/internal/apierr"

// A guardrail is an organization's rule list that binds every principal of
// one kind in every project the organization owns, whatever roles they hold
// there. It is written in the project grammar with one rule more: every rule
// forbids. A forbid always wins, so a guardrail can only take away, and
// resolution appends it after everything else a principal holds (Resolve);
// it is never part of an organization resolution, so administering the
// organization, guardrails included, is out of its reach.

// ErrGuardrailAllows answers a guardrail document with a rule that is not a
// forbid. Its params name the rule at fault as "index".
var ErrGuardrailAllows = apierr.New("guardrail_allows", "every rule of a guardrail must forbid")

// ValidateGuardrailDocument checks a document offered as a guardrail: the
// project grammar, as a role's, and then every rule inverted.
func ValidateGuardrailDocument(d Document) error {
	if err := d.Validate(); err != nil {
		return err
	}
	for i, r := range d {
		if !r.Inverted {
			return ErrGuardrailAllows.With(map[string]any{"index": i})
		}
	}
	return nil
}
