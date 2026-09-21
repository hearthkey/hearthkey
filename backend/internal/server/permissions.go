package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"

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
}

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
	rules, err := s.projects.Rules(r.Context(), project.ID, c.Principal)
	if err != nil {
		s.internalError(w, r, err)
		return permission{}, false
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
	return permission{project: project, caller: c, rules: rules}, true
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

// may answers a question about the project itself, which takes no resource.
func (p permission) may(subject authz.Subject, action authz.Action) bool {
	return p.rules.Allowed(subject, action, nil)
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
