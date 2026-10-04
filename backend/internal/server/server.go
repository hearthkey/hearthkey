// Package server wires the HTTP router, middleware and handlers.
package server

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hearthkey/hearthkey/backend/internal/audit"
	"github.com/hearthkey/hearthkey/backend/internal/auth"
	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/config"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/kms"
	"github.com/hearthkey/hearthkey/backend/internal/license"
	"github.com/hearthkey/hearthkey/backend/internal/mail"
	"github.com/hearthkey/hearthkey/backend/internal/metrics"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/organizations"
	"github.com/hearthkey/hearthkey/backend/internal/photos"
	"github.com/hearthkey/hearthkey/backend/internal/projects"
	"github.com/hearthkey/hearthkey/backend/internal/secrets"
	"github.com/hearthkey/hearthkey/backend/internal/store"
	"github.com/hearthkey/hearthkey/backend/internal/web"
)

// Server holds the dependencies handlers need.
type Server struct {
	cfg       config.Config
	pool      *pgxpool.Pool
	ring      *kms.Ring
	auth      *auth.Service
	users     *auth.Users
	projects  *projects.Service
	secrets   *secrets.Service
	photos    *photos.Service
	mail      *mail.Mailer
	license   license.Manager
	orgs      organizations.Layer
	metrics   Metrics // what the middleware cannot count; nil when off
	log       *slog.Logger
	started   time.Time
	uiVersion string
}

// Metrics is what the handlers count themselves, beside the request
// timings the middleware records. internal/metrics implements it; a server
// built without metrics counts nothing.
type Metrics interface {
	PhotoMetrics
	MFAMetrics
	PermissionMetrics
	LinkMetrics
}

// Options are the seams main wires from configuration. A nil field takes
// the default: an audit sink and a mailer that write to the log, and no
// request metrics.
type Options struct {
	Audit audit.Sink
	// Mail is the only type a handler or service may call to send mail;
	// nothing under internal/server calls a Sender directly.
	Mail *mail.Mailer
	// Metrics, when set, times every request under its route template. The
	// scrape endpoint is main's, on its own listener.
	Metrics *metrics.Metrics
	// License is the instance's licence: the named feature checks and the
	// licence page. Nil is license.Community, which holds no licence and
	// contacts nothing; main wires in the implementation that does.
	License license.Manager
	// Organizations is what the open server asks of the organization layer:
	// the door at an organization's projects, what organizations require at
	// sign-in, and whether a project may be placed in or moved out of one.
	// Nil is organizations.Community, which has none.
	Organizations organizations.Layer
	// Extensions mount routes the open server does not define, inside the
	// authenticated group, lending them the Host: the enterprise tree's
	// organization routes. Nil mounts nothing.
	Extensions []Extension
}

// Extension is a set of routes plugged into the router from outside the open
// packages. Mount is called once, while the router is built, inside the group
// every authenticated route sits in, so a request it serves has a caller.
type Extension interface {
	Mount(r chi.Router, host Host)
}

// New builds the root http.Handler. pool and ring may be nil in tests;
// readiness then reports unavailable, no data key version is reported, and
// routes that need storage answer 503.
func New(cfg config.Config, pool *pgxpool.Pool, ring *kms.Ring, log *slog.Logger, opts Options) http.Handler {
	if opts.Audit == nil {
		opts.Audit = audit.NewLogSink(log)
	}
	if opts.Mail == nil {
		opts.Mail = mail.NewMailer(mail.NewLogSender(log), opts.Audit, log)
	}
	if opts.License == nil {
		opts.License = license.Community{}
	}
	if opts.Organizations == nil {
		opts.Organizations = organizations.Community{}
	}
	s := &Server{cfg: cfg, pool: pool, ring: ring, mail: opts.Mail, license: opts.License, orgs: opts.Organizations, log: log, started: time.Now()}
	// Guarded rather than assigned straight across: a nil *metrics.Metrics in
	// an interface field is not a nil interface.
	if opts.Metrics != nil {
		s.metrics = opts.Metrics
	}
	if pool != nil {
		st := store.New(pool)
		// Every event about something inside a project an organization owns
		// carries that organization, whichever service recorded it.
		opts.Audit = audit.WithProjectOrganizations(opts.Audit, st.ProjectOrganization)
		// A passkey is bound to an origin, so what this server can host comes
		// from the configured URLs and nothing a request carries. With no
		// public HTTPS origin the relying party is the zero value, passkeys
		// are off, and every route that needs one says so.
		rp := auth.NewRelyingParty(cfg.PublicURL, cfg.WebURL)
		if !rp.Available() {
			log.Info("passkeys are off", "reason", "HEARTHKEY_PUBLIC_URL must be set and be https, or localhost")
		} else {
			log.Info("passkeys", "rp_id", rp.ID, "origins", rp.Origins)
		}
		s.auth = auth.NewService(st, ring, opts.Audit, opts.Mail, log, cfg.KeyPolicy, rp, cfg.SetupToken())
		s.auth.UseOrganizations(opts.Organizations)
		// Every mailed or displayed link comes from the configured public
		// URL, never from a request.
		s.users = auth.NewUsers(st, s.auth, opts.Audit, opts.Mail, mail.NewLinks(cfg.PublicURL), log)
		s.users.UseLicense(opts.License)
		s.projects = projects.NewService(st, opts.Audit)
		s.projects.UseLicense(opts.License)
		s.photos = photos.NewService(st, opts.Audit, log)
		if ring != nil {
			s.secrets = secrets.NewService(st, ring, opts.Audit, cfg.KeyPolicy)
		}
	}

	// The web UI: a directory on disk if configured, else whatever was embedded at build time.
	var ui fs.FS
	switch bundled, ok := web.Bundled(); {
	case cfg.StaticDir != "":
		ui = os.DirFS(cfg.StaticDir)
	case ok:
		ui = bundled
	}
	s.uiVersion = web.Version(ui)
	if cfg.WebURL != "" {
		log.Info("web ui", "source", "external", "url", cfg.WebURL)
	} else {
		log.Info("web ui", "version", s.uiVersion, "source", uiSource(cfg.StaticDir, ui))
	}

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	if opts.Metrics != nil {
		r.Use(opts.Metrics.Middleware)
	}
	r.Use(requestLogger(log))
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(60 * time.Second))
	r.Use(middleware.Compress(5))

	r.Get("/healthz", s.healthz)
	r.Get("/readyz", s.readyz)

	r.Route("/api", func(api chi.Router) {
		api.Use(noStore)
		// Every route here takes JSON but the photo upload; see allowJSONBody.
		api.Use(allowJSONBody)
		api.NotFound(func(w http.ResponseWriter, _ *http.Request) {
			httpx.Fail(w, http.StatusNotFound, errRouteNotFound)
		})
		api.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
			httpx.Fail(w, http.StatusMethodNotAllowed, errMethodNotAllowed)
		})
		api.Route("/v1", func(v1 chi.Router) {
			v1.Get("/status", s.status)

			v1.Group(func(db chi.Router) {
				db.Use(s.requireDatabase)
				db.Post("/setup", s.setup)
				db.Post("/auth/login", s.login)
				// The second step of a sign-in. The challenge token in
				// the body is the whole credential and is not a session,
				// so neither route sits behind requireAuth; presenting one
				// as a bearer token is unauthorized like any other string.
				db.Post("/auth/mfa/totp", s.completeTOTP)
				db.Post("/auth/mfa/recovery", s.completeRecovery)
				db.Post("/auth/mfa/passkey/options", s.beginPasskeyMFA)
				db.Post("/auth/mfa/passkey", s.completePasskeyMFA)
				// Setting a factor up inside the sign-in, for somebody the
				// instance policy applies to who has none. These four sit
				// behind nothing for the same reason as the pair above: the
				// mfa_enroll challenge in the body is the whole protection,
				// it resolves on no other route, and no session exists until
				// one of the two finishing routes issues it.
				db.Post("/auth/mfa/enroll/totp", s.beginEnrolTOTP)
				db.Post("/auth/mfa/enroll/totp:confirm", s.confirmEnrolTOTP)
				db.Post("/auth/mfa/enroll/passkey/options", s.beginEnrolPasskey)
				db.Post("/auth/mfa/enroll/passkey", s.completeEnrolPasskey)
				// A passkey may also be the whole sign-in: a discoverable
				// credential with user verification is possession plus a
				// biometric or a PIN. These two sit behind nothing for the
				// same reason the pair above do — the challenge is the whole
				// protection, and the challenge id the second one carries is
				// a lookup handle that authenticates nothing on its own.
				db.Post("/auth/passkey/options", s.beginPasskeyLogin)
				db.Post("/auth/passkey", s.completePasskeyLogin)
				db.Post("/auth/identity/login", s.identityLogin)
				db.Post("/auth/cli", s.startCLILogin)
				db.Post("/auth/cli/{id}/poll", s.pollCLILogin)

				// The routes a single-use link authenticates. The token in
				// the path is the whole credential, so none of them sits
				// behind requireAuth, and none of them says whether an
				// account exists.
				db.Get("/invitations/{token}", s.getInvitation)
				db.Post("/invitations/{token}:accept", s.acceptInvitation)
				db.Post("/auth/password/forgot", s.forgotPassword)
				db.Post("/auth/password/reset", s.resetPassword)
				// Confirming a new address is a link like the two above:
				// the token is the whole credential, and whoever opens the
				// message may not be signed in anywhere.
				db.Post("/account/email:confirm", s.confirmEmailChange)

				db.Group(func(authed chi.Router) {
					authed.Use(s.requireAuth)
					authed.Post("/auth/logout", s.logout)
					authed.Get("/auth/me", s.me)
					// Changing the password needs the session to have
					// re-proved itself, for anyone who has a factor: the
					// current password in the body is not proof that the
					// person who set it is at the keyboard now.
					authed.With(requireUser, s.requireStepUp).Put("/auth/password", s.changePassword)
					authed.With(requireUser).Post("/auth/step-up", s.stepUp)
					authed.With(requireUser).Post("/auth/step-up/passkey/options", s.beginPasskeyStepUp)
					authed.With(requireUser).Post("/auth/step-up/passkey", s.completePasskeyStepUp)
					authed.With(requireUser).Get("/auth/cli/{id}", s.getCLILogin)
					authed.With(requireUser).Post("/auth/cli/{id}/approve", s.approveCLILogin)
					authed.With(requireUser).Post("/auth/cli/{id}/deny", s.denyCLILogin)

					// People. Every route here is an instance administrator's
					// except the directory, which anyone with a session may
					// ask so that they can find someone to give access to.
					authed.Group(func(us chi.Router) {
						us.Use(requireUser)
						us.With(s.requireInstanceAdmin(authz.SubjectMember, authz.ActionRead)).Get("/users", s.listUsers)
						us.With(s.requireInstanceAdmin(authz.SubjectMember, authz.ActionCreate)).Post("/users", s.inviteUser)
						us.With(s.requireInstanceAdmin(authz.SubjectMember, authz.ActionRead)).Get("/users/{id}", s.getUser)
						us.With(s.requireInstanceAdmin(authz.SubjectMember, authz.ActionEdit)).Patch("/users/{id}", s.patchUser)
						us.With(s.requireInstanceAdmin(authz.SubjectMember, authz.ActionDelete)).Delete("/users/{id}", s.deleteUser)
						us.With(s.requireInstanceAdmin(authz.SubjectMember, authz.ActionEdit)).Post("/users/{id}:resend-invite", s.resendInvite)
						us.With(s.requireInstanceAdmin(authz.SubjectMember, authz.ActionEdit)).Post("/users/{id}:reset-password", s.resetUserPassword)
						// Taking every factor away from somebody who lost them
						// all. It is not a password reset: they sign in with the
						// password they already have.
						us.With(s.requireInstanceAdmin(authz.SubjectMember, authz.ActionEdit)).Post("/users/{id}:reset-mfa", s.resetUserMFA)
						us.Get("/directory/users", s.directoryUsers)
					})

					// The account: what a person does to themselves.
					// Every route is a user session's own, so none of
					// them takes an id saying whose account it is.
					authed.Group(func(acct chi.Router) {
						acct.Use(requireUser)
						acct.Get("/account", s.getAccount)
						acct.Patch("/account", s.patchAccount)
						acct.With(s.requireStepUp).Post("/account/email", s.startEmailChange)
						acct.Delete("/account/email", s.cancelEmailChange)
						acct.Get("/account/sessions", s.listSessions)
						acct.Delete("/account/sessions/{id}", s.revokeSession)
						acct.Post("/account/sessions:revoke-others", s.revokeOtherSessions)

						// Two-step verification. Reading what is set up needs
						// only a session; every change to it needs the session
						// to have re-proved itself, which is what stops a
						// borrowed unlocked laptop from quietly adding a factor.
						acct.Get("/account/mfa", s.getMFA)
						acct.With(s.requireStepUp).Post("/account/mfa/totp", s.beginTOTP)
						acct.With(s.requireStepUp).Post("/account/mfa/totp:confirm", s.confirmTOTP)
						acct.With(s.requireStepUp).Delete("/account/mfa/totp", s.deleteTOTP)
						acct.With(s.requireStepUp).Post("/account/mfa/recovery-codes:regenerate", s.regenerateRecoveryCodes)

						// Passkeys. Reading and renaming are cosmetic;
						// registering one and removing one change what signs
						// this account in, so they take the step-up too.
						acct.Get("/account/passkeys", s.listPasskeys)
						acct.With(s.requireStepUp).Post("/account/passkeys/options", s.beginPasskeyRegistration)
						acct.With(s.requireStepUp).Post("/account/passkeys", s.finishPasskeyRegistration)
						acct.Patch("/account/passkeys/{id}", s.renamePasskey)
						acct.With(s.requireStepUp).Delete("/account/passkeys/{id}", s.deletePasskey)
					})

					// What an administrator decided about the instance itself:
					// whether a second factor is required of anybody, and which
					// built-in project roles are offered.
					authed.Group(func(is chi.Router) {
						is.Use(requireUser)
						is.With(s.requireInstanceAdmin(subjectSettings, authz.ActionRead)).
							Get("/instance/settings", s.getInstanceSettings)
						is.With(s.requireInstanceAdmin(subjectSettings, authz.ActionEdit)).
							Patch("/instance/settings", s.patchInstanceSettings)
					})

					// The instance's licence. Installing a key checks it in
					// with the licence service at once; nothing here is
					// needed to read, use or remove anything licensed.
					authed.Group(func(li chi.Router) {
						li.Use(requireUser)
						li.With(s.requireInstanceAdmin(subjectLicense, authz.ActionRead)).
							Get("/instance/license", s.getLicense)
						li.With(s.requireInstanceAdmin(subjectLicense, authz.ActionEdit)).
							Put("/instance/license", s.putLicense)
						li.With(s.requireInstanceAdmin(subjectLicense, authz.ActionDelete)).
							Delete("/instance/license", s.deleteLicense)
						li.With(s.requireInstanceAdmin(subjectLicense, authz.ActionEdit)).
							Post("/instance/license:check-in", s.checkInLicense)
					})

					// Instance privileges: what someone may do on the instance
					// itself without being an administrator. Granting one
					// changes what another person may do, so it takes the same
					// permission as changing their membership does.
					authed.Group(func(ip chi.Router) {
						ip.Use(requireUser)
						ip.With(s.requireInstanceAdmin(authz.SubjectMember, authz.ActionRead)).
							Get("/instance/privileges", s.listInstancePrivileges)
						ip.With(s.requireInstanceAdmin(authz.SubjectMember, authz.ActionGrantPrivileges)).
							Post("/instance/privileges", s.grantInstancePrivilege)
						ip.With(s.requireInstanceAdmin(authz.SubjectMember, authz.ActionGrantPrivileges)).
							Delete("/instance/privileges/{id}", s.revokeInstancePrivilege)
					})

					// Groups: named sets of people and identities that join a
					// project as one. Making them and deciding who is in them
					// is an instance administrator's; attaching one to a
					// project is that project's membership routes, so a
					// project administrator can use a group without being able
					// to add themselves to one that reaches somewhere else.
					authed.Group(func(gr chi.Router) {
						gr.Use(requireUser)
						gr.With(s.requireInstanceAdmin(authz.SubjectGroups, authz.ActionRead)).
							Get("/groups", s.listGroups)
						gr.With(s.requireInstanceAdmin(authz.SubjectGroups, authz.ActionCreate)).
							Post("/groups", s.createGroup)
						gr.With(s.requireInstanceAdmin(authz.SubjectGroups, authz.ActionRead)).
							Get("/groups/{id}", s.getGroup)
						gr.With(s.requireInstanceAdmin(authz.SubjectGroups, authz.ActionEdit)).
							Patch("/groups/{id}", s.patchGroup)
						gr.With(s.requireInstanceAdmin(authz.SubjectGroups, authz.ActionDelete)).
							Delete("/groups/{id}", s.deleteGroup)
						gr.With(s.requireInstanceAdmin(authz.SubjectGroups, authz.ActionRead)).
							Get("/groups/{id}/members", s.listGroupMembers)
						gr.With(s.requireInstanceAdmin(authz.SubjectGroups, authz.ActionEdit)).
							Post("/groups/{id}/members", s.addGroupMember)
						gr.With(s.requireInstanceAdmin(authz.SubjectGroups, authz.ActionEdit)).
							Delete("/groups/{id}/members/{memberId}", s.removeGroupMember)
					})

					authed.Group(func(ids chi.Router) {
						ids.Use(requireUser)
						ids.Get("/identities", s.listIdentities)
						ids.Post("/identities", s.createIdentity)
						ids.Get("/identities/{id}", s.getIdentity)
						ids.Patch("/identities/{id}", s.patchIdentity)
						ids.Post("/identities/{id}/rotate", s.rotateIdentity)
						ids.Delete("/identities/{id}", s.deleteIdentity)
					})

					// Projects and environments. Every route under
					// /projects/{project} resolves the caller's memberships
					// of it and asks internal/authz what they may do, so a
					// route is no longer user-only unless the thing it does
					// belongs to a person: creating a project and the three
					// an instance administrator alone may call.
					authed.Group(func(pr chi.Router) {
						pr.Get("/projects", s.listProjects)
						// Creating a project is a permission of the level it is
						// created at: the instance's project: create (an
						// administrator holds it, and so does whoever was granted
						// it as an instance privilege), or that of the
						// organization the body names.
						pr.With(requireUser).Post("/projects", s.createProject)
						pr.Get("/projects/{project}", s.getProject)
						pr.Patch("/projects/{project}", s.patchProject)
						pr.Delete("/projects/{project}", s.deleteProject)
						pr.With(requireUser).Post("/projects/{project}:join", s.joinProject)
						pr.With(requireUser).Post("/projects/{project}:leave", s.leaveProject)
						pr.With(requireUser).Post("/projects/{project}:restore", s.restoreProject)
						pr.With(requireUser).Post("/projects/{project}:purge", s.purgeProject)
						pr.Get("/projects/{project}/permissions", s.projectPermissions)
						pr.Get("/projects/{project}/environments", s.listEnvironments)
						pr.Post("/projects/{project}/environments", s.createEnvironment)
						pr.Patch("/projects/{project}/environments/{env}", s.patchEnvironment)
						pr.Delete("/projects/{project}/environments/{env}", s.deleteEnvironment)
					})

					// Who may reach a project. Which permission each route
					// asks for follows from the kind of principal the
					// membership is about, and changing the roles on one
					// needs grant-privileges beside it.
					authed.Group(func(ms chi.Router) {
						ms.Get("/projects/{project}/memberships", s.listMemberships)
						ms.Post("/projects/{project}/memberships", s.addMembership)
						ms.Get("/projects/{project}/memberships/{id}", s.getMembership)
						ms.Patch("/projects/{project}/memberships/{id}", s.patchMembership)
						ms.Delete("/projects/{project}/memberships/{id}", s.deleteMembership)
						// An additional privilege is a rule list on one
						// membership. Reading it is part of reading that
						// membership; granting one changes what somebody else
						// may do, so it asks for grant-privileges.
						const priv = "/projects/{project}/memberships/{id}/privileges"
						ms.Get(priv, s.listPrivileges)
						ms.Post(priv, s.addPrivilege)
						ms.Patch(priv+"/{slug}", s.patchPrivilege)
						ms.Delete(priv+"/{slug}", s.deletePrivilege)
					})

					// A project's own roles, and the explainer that says why
					// somebody can or cannot do something here.
					authed.Group(func(ro chi.Router) {
						ro.Get("/projects/{project}/roles", s.listRoles)
						ro.Post("/projects/{project}/roles", s.createRole)
						ro.Get("/projects/{project}/roles/{slug}", s.getRole)
						ro.Patch("/projects/{project}/roles/{slug}", s.patchRole)
						ro.Delete("/projects/{project}/roles/{slug}", s.deleteRole)
						ro.Post("/projects/{project}/permissions:check", s.checkPermissions)
					})

					// Folders and secrets live in an environment of a
					// project. An identity reaches them through its own
					// memberships, like anybody else, so none of these is
					// user-only: what a caller may see, describe, read and
					// write is the permission check's answer.
					authed.Group(func(sec chi.Router) {
						sec.Use(s.requireKeyRing)
						// The grid spans every environment of the project at
						// once, so it hangs directly off /projects/{project}
						// rather than one environment of it.
						sec.Get("/projects/{project}/secrets:overview", s.secretsOverview)
						// The folder tree is the project's, shared by every
						// environment, so it hangs off the project too.
						sec.Get("/projects/{project}/folders", s.listFolders)
						sec.Post("/projects/{project}/folders", s.createFolder)
						sec.Patch("/projects/{project}/folders/{id}", s.patchFolder)
						sec.Delete("/projects/{project}/folders/{id}", s.deleteFolder)
						const env = "/projects/{project}/environments/{env}"
						sec.Get(env+"/secrets", s.listSecrets)
						sec.Post(env+"/secrets:export", s.exportSecrets)
						sec.Post(env+"/secrets:move", s.moveSecrets)
						sec.Get(env+"/secrets/*", s.secretByKey)
						sec.Put(env+"/secrets/*", s.putSecret)
						sec.Delete(env+"/secrets/*", s.deleteSecret)
					})

					// Routes plugged in from outside the open packages: the
					// organizations, when the enterprise tree is wired in.
					// Each is decided by its own handlers, below the same
					// authentication as everything here.
					for _, e := range opts.Extensions {
						authed.Group(func(ext chi.Router) { e.Mount(ext, s) })
					}

					// Profile photos. The upload is the one route whose body
					// is not JSON, so it is exempt from the content-type
					// check and decides the type by sniffing the bytes; the
					// same-site check that guards cookie-authenticated writes
					// applies to it as to every other write, in requireAuth.
					// Anyone signed in may fetch a photo, an identity
					// included, because it is drawn beside a name wherever
					// one appears; only an administrator may remove someone
					// else's.
					authed.Group(func(ph chi.Router) {
						ph.With(requireUser).Put("/account/photo", s.putAccountPhoto)
						ph.With(requireUser).Delete("/account/photo", s.deleteAccountPhoto)
						ph.Get("/users/{id}/photo", s.getUserPhoto)
						ph.With(requireUser, s.requireInstanceAdmin(authz.SubjectMember, authz.ActionEdit)).
							Delete("/users/{id}/photo", s.deleteUserPhoto)
					})
				})
			})
		})
	})

	// Everything that is not an API route is the single-page app (or the
	// placeholder page), unless the UI lives elsewhere, in which case send the
	// browser there with the same path and query.
	if cfg.WebURL != "" {
		r.NotFound(redirectToWeb(cfg.WebURL))
	} else {
		r.NotFound(web.Handler(ui).ServeHTTP)
	}
	return r
}

// noStore keeps API responses out of every cache. Secret values ride on
// cookie-authenticated GETs and tokens on POST bodies, and neither may land
// in a browser's disk cache or a shared proxy. Pragma is for HTTP/1.0
// intermediaries that predate Cache-Control.
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Pragma", "no-cache")
		next.ServeHTTP(w, r)
	})
}

// redirectToWeb points non-API requests at the external web UI.
func redirectToWeb(webURL string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		// The origin is the operator's configured web UI; only the path and
		// query come from the request, so this cannot leave that origin.
		http.Redirect(w, r, webURL+r.URL.RequestURI(), http.StatusTemporaryRedirect) //nolint:gosec // origin is config, not input
	}
}

func uiSource(staticDir string, ui fs.FS) string {
	switch {
	case staticDir != "":
		return staticDir
	case ui != nil:
		return "embedded"
	default:
		return "none"
	}
}

// requestInfo is what the request log learns after the middleware chain has
// started: the caller, once authentication resolved it, the project and
// environment the request addressed, and on folder and secret routes the
// folder and the key name (logged as "folder", since "path" is the URL's).
// Never a value. The logger puts one in the context; requireAuth and the
// handlers fill it in.
type requestInfo struct {
	actor   *model.Principal
	project string
	env     string
	path    string
	key     string
}

type requestInfoKey struct{}

// noteActor records the authenticated caller for the request log.
func noteActor(ctx context.Context, p model.Principal) {
	if info, ok := ctx.Value(requestInfoKey{}).(*requestInfo); ok {
		info.actor = &p
	}
}

// noteProject records the project, and where one applies the environment, a
// request addressed, by slug. An empty environment leaves that field out.
func noteProject(ctx context.Context, project, env string) {
	if info, ok := ctx.Value(requestInfoKey{}).(*requestInfo); ok {
		info.project, info.env = project, env
	}
}

// notePath records the folder a request addresses for the request log.
func notePath(ctx context.Context, path string) {
	if info, ok := ctx.Value(requestInfoKey{}).(*requestInfo); ok {
		info.path = path
	}
}

// noteAddress records the folder and key a secret request addresses for the
// request log. It never records a value.
func noteAddress(ctx context.Context, addr model.Address) {
	if info, ok := ctx.Value(requestInfoKey{}).(*requestInfo); ok {
		info.path, info.key = addr.Path, addr.Key
	}
}

// requestLogger logs one line per request with slog: method, path, status,
// size, duration, remote, request id, plus the actor (principal type and id)
// once known, the project and environment the request resolved to, and the
// folder and key name on folder and secret routes, so reads are attributable
// as well as writes.
func requestLogger(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			info := &requestInfo{}
			r = r.WithContext(context.WithValue(r.Context(), requestInfoKey{}, info))
			start := time.Now()
			defer func() {
				attrs := []any{
					"method", r.Method,
					// The path is scrubbed because a single-use link is a
					// page of the web UI: /invite/hki_… arrives here whole.
					"path", scrubTokens(r.URL.Path),
					"status", ww.Status(),
					"bytes", ww.BytesWritten(),
					"duration", time.Since(start),
					"remote", r.RemoteAddr,
					"request_id", middleware.GetReqID(r.Context()),
				}
				if info.actor != nil {
					attrs = append(attrs, "actor_type", info.actor.Type, "actor_id", info.actor.ID)
				}
				if info.project != "" {
					attrs = append(attrs, "project", info.project)
				}
				if info.env != "" {
					attrs = append(attrs, "env", info.env)
				}
				if info.path != "" {
					attrs = append(attrs, "folder", info.path)
				}
				if info.key != "" {
					attrs = append(attrs, "key", info.key)
				}
				switch {
				case ww.Status() >= 500:
					log.Error("request", attrs...)
				case strings.HasPrefix(r.URL.Path, "/api/"):
					log.Info("request", attrs...)
				default:
					log.Debug("request", attrs...)
				}
			}()
			next.ServeHTTP(ww, r)
		})
	}
}
