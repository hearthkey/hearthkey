package api

import (
	"github.com/hearthkey/hearthkey-backend/internal/authz"
)

// PermissionsResponse is returned by GET /projects/{project}/permissions: the
// caller's own rules, resolved, for a client to decide what to offer. It is
// what the web UI asks for on every project page.
type PermissionsResponse struct {
	Permissions authz.Document `json:"permissions"`
	Roles       []string       `json:"roles"`
}

// CheckRequest is the question POST …/permissions:check asks: may this
// principal do this to that, here.
type CheckRequest struct {
	Subject     Subject `json:"subject"`
	On          string  `json:"on"`
	Action      string  `json:"action"`
	Environment string  `json:"environment"`
	SecretPath  string  `json:"secretPath"`
	SecretName  string  `json:"secretName"`
}

// CheckResponse is the verdict and the rules behind it: every rule that
// matched, which role or privilege it came from, how that was held, and where
// the rule sits in that document.
type CheckResponse struct {
	Allowed bool                  `json:"allowed"`
	Reason  string                `json:"reason"`
	Matched []MatchedRuleResponse `json:"matched"`
}

// MatchedRuleResponse is one rule that applied to the question.
type MatchedRuleResponse struct {
	Effect string `json:"effect"`
	Source string `json:"source"`
	Slug   string `json:"slug"`
	Via    string `json:"via"`
	// RuleIndex is where the rule sits in its own document, so that a client
	// can point at the rule somebody wrote.
	RuleIndex int        `json:"ruleIndex"`
	Rule      authz.Rule `json:"rule"`
}

// NewPermissionsResponse renders a caller's resolved rules. A caller whose
// roles carry no rule answers an empty document, never null.
func NewPermissionsResponse(rules authz.Resolution) PermissionsResponse {
	res := PermissionsResponse{Permissions: rules.Rules, Roles: RoleSlugs(rules.Roles)}
	if res.Permissions == nil {
		res.Permissions = authz.Document{}
	}
	return res
}

// NewCheckResponse renders a verdict with the rules that decided it, each
// traced back through rules to the document it came from.
func NewCheckResponse(decision authz.Decision, rules authz.Resolution) CheckResponse {
	res := CheckResponse{
		Allowed: decision.Allowed, Reason: string(decision.Reason),
		Matched: make([]MatchedRuleResponse, 0, len(decision.Matched)),
	}
	for _, m := range decision.Matched {
		matched := MatchedRuleResponse{Effect: string(m.Effect), Rule: m.Rule}
		if origin, index, ok := rules.Explain(m.Index); ok {
			matched.Source, matched.Slug, matched.Via, matched.RuleIndex = origin.Source, origin.Slug, origin.Via, index
		}
		res.Matched = append(res.Matched, matched)
	}
	return res
}
