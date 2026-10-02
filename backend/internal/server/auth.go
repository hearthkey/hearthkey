package server

import (
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/api"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// requireAuth resolves the bearer token, or failing that the session
// cookie, and puts the caller in the context. Every failure is a 401 with the
// same body, so a client cannot tell an unknown token from an expired one. A
// state-changing request authenticated by the cookie must come from this
// site; see sameSiteRequest.
func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r)
		viaCookie := false
		if !ok {
			token, ok = sessionFromCookie(r)
			viaCookie = true
		}
		if !ok {
			w.Header().Set("WWW-Authenticate", `Bearer realm="hearthkey"`)
			httpx.Fail(w, http.StatusUnauthorized, auth.ErrUnauthenticated)
			return
		}
		caller, err := s.auth.Authenticate(r.Context(), token)
		switch {
		case errors.Is(err, auth.ErrUnauthenticated):
			w.Header().Set("WWW-Authenticate", `Bearer realm="hearthkey", error="invalid_token"`)
			httpx.Fail(w, http.StatusUnauthorized, err)
			return
		case err != nil:
			s.internalError(w, r, err)
			return
		}
		noteActor(r.Context(), caller.Principal)
		ctx := auth.WithCaller(r.Context(), caller)
		if viaCookie {
			if !sameSiteRequest(r) {
				s.log.Warn("cross-site request rejected", "method", r.Method, "path", scrubTokens(r.URL.Path), "origin", r.Header.Get("Origin"), "sec_fetch_site", r.Header.Get("Sec-Fetch-Site"))
				httpx.Fail(w, http.StatusForbidden, errCrossSiteRequest)
				return
			}
			ctx = withCookieAuth(ctx)
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// requireUser rejects identities. Everything an identity may do is listed
// explicitly; the default for a route is users only.
func requireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, ok := auth.CallerFrom(r.Context()); !ok || !c.IsUser() {
			httpx.Fail(w, http.StatusForbidden, auth.ErrForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireDatabase turns the nil-store test configuration into a clean 503
// instead of a panic on routes that need storage.
func (s *Server) requireDatabase(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.auth == nil {
			unavailable(w, "database")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireKeyRing is requireDatabase's counterpart for routes that need the
// data key ring; only a test configuration lacks one.
func (s *Server) requireKeyRing(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.secrets == nil {
			unavailable(w, "keys")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func bearerToken(r *http.Request) (string, bool) {
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	token = strings.TrimSpace(token)
	return token, token != ""
}

// internalError logs what went wrong and answers the opaque 500. The path and
// the error text are scrubbed through the same function the request log uses:
// a route that takes a single-use token has it in the path, and a failing
// query can carry it into the error string.
func (s *Server) internalError(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Error("request failed", "method", r.Method, "path", scrubTokens(r.URL.Path), "err", scrubTokens(err.Error()))
	httpx.Fail(w, http.StatusInternalServerError, httpx.ErrInternal)
}

// respondSession answers setup and login. A browser asks for the session as
// a cookie, which keeps the token out of script reach; everything else gets
// it in the body.
func (s *Server) respondSession(w http.ResponseWriter, r *http.Request, status int, u model.User, sess auth.Session, cookie bool) {
	res := api.NewSessionResponse(u, sess)
	if cookie {
		setSessionCookie(w, r, sess.Token)
		res.Token = ""
		if !requestIsTLS(r) {
			s.log.Warn("session cookie issued without Secure because the request came over plain HTTP; put TLS in front", "remote", r.RemoteAddr)
		}
	}
	httpx.JSON(w, status, res)
}

// isNameError reports whether err is one of the first/last name checks.
func isNameError(err error) bool {
	for _, e := range model.NameErrors {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

// setup creates the admin user. 409 once any user exists, and 401 on a server
// that requires a setup token when the request does not carry it.
func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	var req api.SetupRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	user, sess, err := s.auth.Setup(r.Context(), req.Email, req.Password, req.FirstName, req.LastName, req.SetupToken, s.origin(r))
	var limited *auth.RateLimitedError
	switch {
	case errors.As(err, &limited):
		rateLimited(w, retryAfterSeconds(limited.RetryAfter))
	case errors.Is(err, auth.ErrSetupTokenInvalid):
		httpx.Fail(w, http.StatusUnauthorized, err)
	case errors.Is(err, auth.ErrSetupComplete):
		httpx.Fail(w, http.StatusConflict, err)
	case errors.Is(err, auth.ErrInvalidEmail), errors.Is(err, auth.ErrWeakPassword), isNameError(err):
		httpx.Fail(w, http.StatusBadRequest, err)
	case err != nil:
		s.internalError(w, r, err)
	default:
		s.respondSession(w, r, http.StatusCreated, user, sess, req.Cookie)
	}
}

// login exchanges email and password for a session token, or, for a person
// with a second factor, for the challenge that has to be completed first. The
// second shape carries no cookie and no token: nothing a client holds after it
// will authenticate anything.
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var req api.LoginRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	res, err := s.auth.Login(r.Context(), req.Email, req.Password, s.origin(r))
	var limited *auth.RateLimitedError
	switch {
	case errors.As(err, &limited):
		rateLimited(w, retryAfterSeconds(limited.RetryAfter))
	case errors.Is(err, auth.ErrInvalidCredentials):
		httpx.Fail(w, http.StatusUnauthorized, err)
	case errors.Is(err, auth.ErrAccountDisabled):
		// Only ever answered after the right password, so the code tells
		// nobody who does not already hold the credentials anything.
		httpx.Fail(w, http.StatusUnauthorized, err)
	case err != nil:
		s.internalError(w, r, err)
	default:
		s.respondLogin(w, r, res, req.Cookie)
	}
}

// logout revokes the calling token, or with {"everywhere": true} every
// token of the caller's principal, and clears the session cookie when that
// is how the caller arrived.
func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	var req api.LogoutRequest
	if r.ContentLength != 0 {
		if err := httpx.Decode(r, &req); err != nil {
			httpx.Fail(w, http.StatusBadRequest, err)
			return
		}
	}
	c, _ := auth.CallerFrom(r.Context())
	var err error
	if req.Everywhere {
		_, err = s.auth.LogoutEverywhere(r.Context(), c)
	} else {
		err = s.auth.Logout(r.Context(), c)
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if authenticatedByCookie(r.Context()) {
		clearSessionCookie(w, r)
	}
	w.WriteHeader(http.StatusNoContent)
}

// me describes the calling principal: who they are, the organization that
// owns them and every one they hold a membership of, and what they may
// create. canCreateProjects is what POST /projects with no organization named
// would answer them — the instance's project: create, or for a person an
// organization owns that organization's — and canCreateIdentities the
// instance's identity: create or any organization's.
func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	c, _ := auth.CallerFrom(r.Context())
	var (
		can   api.MeCapabilities
		orgs  api.MeOrganizations
		owner *uuid.UUID
		err   error
	)
	switch {
	case c.User != nil:
		owner = c.User.OrganizationID
	case c.Identity != nil:
		owner = c.Identity.OrganizationID
	}
	if orgs.Owner, err = s.users.OrganizationRef(r.Context(), owner); err != nil {
		s.internalError(w, r, err)
		return
	}
	if orgs.Standings, err = s.users.OrganizationStandings(r.Context(), c.Principal, owner); err != nil {
		s.internalError(w, r, err)
		return
	}
	if can.CanCreateProjects, err = s.users.CanCreateProjects(r.Context(), c.Principal); err != nil {
		s.internalError(w, r, err)
		return
	}
	if can.CanCreateIdentities, err = s.auth.CanCreateIdentities(r.Context(), c.Principal); err != nil {
		s.internalError(w, r, err)
		return
	}
	if c.User != nil {
		for _, o := range orgs.Standings {
			can.CanCreateIdentities = can.CanCreateIdentities || o.Resolution.Allowed(authz.SubjectIdentity, authz.ActionCreate)
			if o.Owner {
				can.CanCreateProjects = o.Resolution.Allowed(authz.SubjectProject, authz.ActionCreate)
			}
		}
		if s.license.OrganizationsEnabled() {
			if can.CanCreateOrganizations, err = authz.CanCreateOrganizations(r.Context(), s.users, c.Principal); err != nil {
				s.internalError(w, r, err)
				return
			}
		}
	}
	// The instance role answers "may I see the administration at all", which
	// every client asks straight after signing in; an identity holds none,
	// and neither does a person an organization owns.
	var role authz.InstanceRole
	if c.User != nil {
		if role, err = s.users.InstanceRole(r.Context(), c.User.ID); err != nil {
			s.internalError(w, r, err)
			return
		}
	}
	httpx.JSON(w, http.StatusOK, api.NewMeResponse(c, can, role, orgs))
}

// changePassword replaces the caller's password and revokes their other sessions.
func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var req api.ChangePasswordRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	err := s.auth.ChangePassword(r.Context(), c, req.CurrentPassword, req.NewPassword, s.clientAddr(r))
	var limited *auth.RateLimitedError
	switch {
	case errors.As(err, &limited):
		rateLimited(w, retryAfterSeconds(limited.RetryAfter))
	case errors.Is(err, auth.ErrInvalidCredentials):
		httpx.Fail(w, http.StatusUnauthorized, errCurrentPasswordWrong)
	case errors.Is(err, auth.ErrWeakPassword):
		httpx.Fail(w, http.StatusBadRequest, err)
	case err != nil:
		s.internalError(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
