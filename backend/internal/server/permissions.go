package server

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/hearthkey/hearthkey-backend/internal/api"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/projects"
	"github.com/hearthkey/hearthkey-backend/internal/secrets"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

// Every route under /projects/{project} starts here. The project in the path
// becomes a row, the caller's memberships of it become a rule list, and the
// route asks that list one question — in Go, for something it names, or as a
// scope the store compiles into the query that reads the rows. A caller who
// holds no membership is told the project does not exist, whatever they asked
// for, so project slugs cannot be probed; every other refusal is
// permission_denied naming the subject and the action.
//
// Nothing here is cached. Resolution is one indexed query per request, which
// is what makes a membership that is removed take effect on the next call.

// permission is what a project route resolved before it ran: the project, the
// caller, and what the caller may do there.
type permission struct {
	project model.Project
	caller  auth.Caller
	rules   authz.Resolution
	// metrics counts the decisions asked of this resolution; nil when the
	// server was built without them.
	metrics Metrics
}

// PermissionMetrics counts the decisions the permission check makes and times
// how long resolving a caller's rules takes. Its labels are the subject, the
// action and the outcome, all fixed enumerations; never a project, a role or a
// person.
type PermissionMetrics interface {
	RecordPermissionDecision(subject, action, outcome string)
	RecordPermissionResolution(seconds float64)
}

// What a decision came to, which is the outcome label.
const (
	decisionAllowed = "allowed"
	decisionDenied  = "denied"
)

// authorize resolves the {project} segment and the caller's rules in it,
// writing the answer itself when the caller may not be told it exists. An
// unknown project and one the caller is not a member of are the same answer.
func (s *Server) authorize(w http.ResponseWriter, r *http.Request) (permission, bool) {
	project, err := s.projects.Project(r.Context(), chi.URLParam(r, "project"))
	if s.projectError(w, r, err) {
		return permission{}, false
	}
	noteProject(r.Context(), project.Slug, "")
	c, _ := auth.CallerFrom(r.Context())
	started := time.Now()
	rules, err := s.projects.Rules(r.Context(), project.ID, c.Principal)
	if err != nil {
		s.internalError(w, r, err)
		return permission{}, false
	}
	if s.metrics != nil {
		// How long resolving one caller's rules takes, which is what would say
		// whether the cache this design leaves out is ever needed.
		s.metrics.RecordPermissionResolution(time.Since(started).Seconds())
	}
	if !rules.Member {
		httpx.Fail(w, http.StatusNotFound, projects.ErrProjectNotFound)
		return permission{}, false
	}
	// A project that requires a second step refuses a password-only session
	// here: after the membership, so a stranger is still told there is no such
	// project, and before the rules are used for anything, so the refusal says
	// why without saying what is inside. Identities are exempt.
	if authz.MfaRequired(project.EnforceMFA, c.Token) {
		httpx.Fail(w, http.StatusForbidden, authz.ErrMfaRequiredForProject)
		return permission{}, false
	}
	return permission{project: project, caller: c, rules: rules, metrics: s.metrics}, true
}

// require is authorize plus one question with no resource behind it, which is
// what every route that is about the project itself asks: environments,
// memberships, roles, the project.
func (s *Server) require(w http.ResponseWriter, r *http.Request, subject authz.Subject, action authz.Action) (permission, bool) {
	p, ok := s.authorize(w, r)
	if !ok {
		return permission{}, false
	}
	if !p.may(subject, action) {
		s.denied(w, r, p, subject, action)
		return permission{}, false
	}
	return p, true
}

// may answers a question about the project itself, which takes no resource,
// and counts the decision. The two labels are the subject and the action a
// route asked about, both from the fixed table in internal/authz.
func (p permission) may(subject authz.Subject, action authz.Action) bool {
	allowed := p.rules.Allowed(subject, action, nil)
	if p.metrics != nil {
		outcome := decisionDenied
		if allowed {
			outcome = decisionAllowed
		}
		p.metrics.RecordPermissionDecision(string(subject), string(action), outcome)
	}
	return allowed
}

// denied writes the refusal and logs what was refused. The log line names the
// caller and the permission, never the rules.
func (s *Server) denied(w http.ResponseWriter, _ *http.Request, p permission, subject authz.Subject, action authz.Action) {
	s.log.Warn("permission denied", "actor_type", p.caller.Principal.Type, "actor_id", p.caller.Principal.ID,
		"project", p.project.Slug, "subject", subject, "action", action)
	httpx.Fail(w, http.StatusForbidden, authz.Denied(subject, action))
}

// locate turns the {project} and {env} segments into the rows behind them and
// resolves what the caller may do there, which is what every route below an
// environment needs. It writes the response and returns false when the project
// or the environment is one the caller may not be told about.
func (s *Server) locate(w http.ResponseWriter, r *http.Request) (secrets.Caller, secrets.Location, bool) {
	p, ok := s.authorize(w, r)
	if !ok {
		return secrets.Caller{}, secrets.Location{}, false
	}
	env, err := s.projects.Environment(r.Context(), p.project.ID, chi.URLParam(r, "env"))
	if s.projectError(w, r, err) {
		return secrets.Caller{}, secrets.Location{}, false
	}
	noteProject(r.Context(), p.project.Slug, env.Slug)
	loc := secrets.Location{ProjectID: p.project.ID, EnvironmentID: env.ID, Environment: env.Slug}
	return secrets.Caller{Caller: p.caller, Access: access(p.rules, env.Slug)}, loc, true
}

// locateProject is locate for the routes that belong to the project rather
// than to one environment of it: the folder tree, which every environment
// shares. The Location names no environment, and the Access is
// projectAccess's.
func (s *Server) locateProject(w http.ResponseWriter, r *http.Request) (secrets.Caller, secrets.Location, bool) {
	p, ok := s.authorize(w, r)
	if !ok {
		return secrets.Caller{}, secrets.Location{}, false
	}
	noteProject(r.Context(), p.project.Slug, "")
	loc := secrets.Location{ProjectID: p.project.ID}
	return secrets.Caller{Caller: p.caller, Access: projectAccess(p.rules)}, loc, true
}

// projectAccess is access for a folder route. A folder is in no environment,
// but the secrets a folder count, a move or a recursive delete reaches are in
// all of them, so every scope is built across environments: each secret row
// is judged against its own environment's slug, read from the e.slug the
// store joins in, never against one bound value. The folder scopes never
// read an environment at all, since secret-folders takes none.
func projectAccess(rules authz.Resolution) secrets.Access {
	scope := func(subject authz.Subject, action authz.Action) store.Scope {
		return store.RuleScopeAcrossEnvironments("e.slug", rules.Filter(subject, action))
	}
	return secrets.Access{
		Describe: scope(authz.SubjectSecrets, authz.ActionDescribeSecret),
		Read:     scope(authz.SubjectSecrets, authz.ActionReadValue),
		Create:   scope(authz.SubjectSecrets, authz.ActionCreate),
		Edit:     scope(authz.SubjectSecrets, authz.ActionEdit),
		Delete:   scope(authz.SubjectSecrets, authz.ActionDelete),
		Folders: secrets.FolderAccess{
			Read:   scope(authz.SubjectSecretFolders, authz.ActionRead),
			Create: scope(authz.SubjectSecretFolders, authz.ActionCreate),
			Edit:   scope(authz.SubjectSecretFolders, authz.ActionEdit),
			Delete: scope(authz.SubjectSecretFolders, authz.ActionDelete),
		},
	}
}

// access turns a resolution into the answers the secrets service applies: the
// caller's rules for one subject and action at a time, each pinned to the
// environment the path resolved to.
//
// The slug is the one Service.Environment resolved and never anything from
// the request: a scope built with an empty slug would make an environment
// rule written as $neq match every row, which is the opposite of what it
// says.
func access(rules authz.Resolution, environment string) secrets.Access {
	scope := func(subject authz.Subject, action authz.Action) store.Scope {
		return store.RuleScope(environment, rules.Filter(subject, action))
	}
	return secrets.Access{
		Describe: scope(authz.SubjectSecrets, authz.ActionDescribeSecret),
		Read:     scope(authz.SubjectSecrets, authz.ActionReadValue),
		Create:   scope(authz.SubjectSecrets, authz.ActionCreate),
		Edit:     scope(authz.SubjectSecrets, authz.ActionEdit),
		Delete:   scope(authz.SubjectSecrets, authz.ActionDelete),
		Folders: secrets.FolderAccess{
			Read:   scope(authz.SubjectSecretFolders, authz.ActionRead),
			Create: scope(authz.SubjectSecretFolders, authz.ActionCreate),
			Edit:   scope(authz.SubjectSecretFolders, authz.ActionEdit),
			Delete: scope(authz.SubjectSecretFolders, authz.ActionDelete),
		},
	}
}

// overviewScope reduces the caller's rules to secrets:describeSecret, the one
// subject and action secrets:overview asks about, compiled to compare a
// rule's environment condition against a column rather than one bound value:
// the query behind it spans every environment of the project, not the one
// Service.Environment would have pinned.
func overviewScope(rules authz.Resolution) store.Scope {
	return store.RuleScopeAcrossEnvironments("e.slug", rules.Filter(authz.SubjectSecrets, authz.ActionDescribeSecret))
}

// PermissionsResponse is returned by GET /projects/{project}/permissions: the
// caller's own rules, resolved, for a client to decide what to offer. It is
// what the web UI asks for on every project page.
type PermissionsResponse struct {
	Permissions authz.Document `json:"permissions"`
	Roles       []string       `json:"roles"`
}

// projectPermissions answers with the caller's resolved rules. Any member may
// ask; it says nothing about anybody else.
func (s *Server) projectPermissions(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authorize(w, r)
	if !ok {
		return
	}
	res := PermissionsResponse{Permissions: p.rules.Rules, Roles: roleSlugs(p.rules.Roles)}
	if res.Permissions == nil {
		res.Permissions = authz.Document{}
	}
	httpx.JSON(w, http.StatusOK, res)
}

// CheckRequest is the question POST …/permissions:check asks: may this
// principal do this to that, here.
type checkRequest struct {
	Subject     api.Subject `json:"subject"`
	On          string      `json:"on"`
	Action      string      `json:"action"`
	Environment string      `json:"environment"`
	SecretPath  string      `json:"secretPath"`
	SecretName  string      `json:"secretName"`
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

// checkPermissions answers why a principal can or cannot do something here. It
// is a read about somebody else, so it needs member: read; the answer names
// the rules that decided and never changes anything.
func (s *Server) checkPermissions(w http.ResponseWriter, r *http.Request) {
	var req checkRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	perm, ok := s.require(w, r, authz.SubjectMember, authz.ActionRead)
	if !ok {
		return
	}
	decision, rules, err := s.projects.Check(r.Context(), perm.project.ID, projects.CheckInput{
		SubjectType: req.Subject.Type, SubjectID: req.Subject.ID,
		On: req.On, Action: req.Action,
		Environment: req.Environment, SecretPath: req.SecretPath, SecretName: req.SecretName,
	})
	if err != nil {
		s.membershipError(w, r, err)
		return
	}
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
	httpx.JSON(w, http.StatusOK, res)
}

// roleSlugs is a caller's roles as the API answers them.
func roleSlugs(roles []authz.RoleSlug) []string {
	out := make([]string, 0, len(roles))
	for _, role := range roles {
		out = append(out, string(role))
	}
	return out
}

// groupSlugs names the groups a caller's access comes through, which is what
// viaGroups is wherever it is a list of slugs rather than of slugs and roles.
func groupSlugs(groups []authz.GroupRoles) []string {
	out := make([]string, 0, len(groups))
	for _, g := range groups {
		out = append(out, g.Slug)
	}
	return out
}

// isInstanceAdmin reports whether the caller administers the instance. It is
// asked inside a handler rather than as a guard where the answer decides
// between two refusals: an administrator's route on a project one is not a
// member of answers project_not_found, not permission_denied, because a
// stranger may not learn that the project is there.
func (s *Server) isInstanceAdmin(r *http.Request, c auth.Caller) (bool, error) {
	if c.User == nil {
		return false, nil
	}
	role, err := s.users.InstanceRole(r.Context(), c.User.ID)
	if err != nil {
		return false, err
	}
	return role == authz.InstanceAdmin, nil
}
