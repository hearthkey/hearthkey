package server

import (
	"errors"
	"net/http"
	"strings"

	"github.com/hearthkey/hearthkey-backend/internal/api"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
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

// UserResponse is a user as the API returns it.
type UserResponse struct {
	ID          string     `json:"id"`
	Email       string     `json:"email"`
	FirstName   string     `json:"firstName"`
	LastName    string     `json:"lastName"`
	DisplayName string     `json:"displayName"`
	PhotoURL    *string    `json:"photoUrl"`
	CreatedAt   httpx.Time `json:"createdAt"`
	UpdatedAt   httpx.Time `json:"updatedAt"`
}

func newUserResponse(u model.User) UserResponse {
	return UserResponse{
		ID:          u.ID.String(),
		Email:       u.Email,
		FirstName:   u.FirstName,
		LastName:    u.LastName,
		DisplayName: u.DisplayName,
		PhotoURL:    api.PhotoURL(u.ID, u.PhotoVersion),
		CreatedAt:   httpx.NewTime(u.CreatedAt),
		UpdatedAt:   httpx.NewTime(u.UpdatedAt),
	}
}

// SessionResponse is returned by setup and login. Token is absent when the
// session was issued as a cookie instead.
type SessionResponse struct {
	Token     string       `json:"token,omitempty"`
	ExpiresAt httpx.Time   `json:"expiresAt"`
	User      UserResponse `json:"user"`
}

func newSessionResponse(u model.User, sess auth.Session) SessionResponse {
	return SessionResponse{Token: sess.Token, ExpiresAt: httpx.NewTime(sess.ExpiresAt), User: newUserResponse(u)}
}

// respondSession answers setup and login. A browser asks for the session as
// a cookie, which keeps the token out of script reach; everything else gets
// it in the body.
func (s *Server) respondSession(w http.ResponseWriter, r *http.Request, status int, u model.User, sess auth.Session, cookie bool) {
	res := newSessionResponse(u, sess)
	if cookie {
		setSessionCookie(w, r, sess.Token)
		res.Token = ""
		if !requestIsTLS(r) {
			s.log.Warn("session cookie issued without Secure because the request came over plain HTTP; put TLS in front", "remote", r.RemoteAddr)
		}
	}
	httpx.JSON(w, status, res)
}

// MeResponse is returned by GET /auth/me.
type MeResponse struct {
	Type model.PrincipalType `json:"type"`
	ID   string              `json:"id"`
	Name string              `json:"name"`
	// Email and the names are set for users.
	Email       string `json:"email,omitempty"`
	FirstName   string `json:"firstName,omitempty"`
	LastName    string `json:"lastName,omitempty"`
	DisplayName string `json:"displayName,omitempty"`
	// InstanceRole is the role a user holds on the instance; empty for an
	// identity, which holds none.
	InstanceRole string `json:"instanceRole,omitempty"`
	// Locale is the language a user chose, null when they chose none.
	Locale *string `json:"locale"`
	// PhotoURL is a user's photo, null when they have none and for an
	// identity, which has no profile.
	PhotoURL *string `json:"photoUrl"`
	// ClientID is set for identities.
	ClientID string `json:"clientId,omitempty"`
	// CanCreateProjects is the resolved answer to whether this caller may
	// create a project, so a client offers the control rather than working the
	// rule out. Always false for an identity.
	CanCreateProjects bool `json:"canCreateProjects"`
	// AuthMethods is what this session proved when it was made: "pwd", and
	// whatever second step went with it. Always present.
	AuthMethods    []string   `json:"authMethods"`
	TokenExpiresAt httpx.Time `json:"tokenExpiresAt"`
}

type setupRequest struct {
	Email     string `json:"email"`
	Password  string `json:"password"`
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	// SetupToken is what a server started with HEARTHKEY_REQUIRE_SETUP_TOKEN
	// asks for; it is ignored by one that does not.
	SetupToken string `json:"setupToken"`
	// Cookie asks for the session as an http-only cookie instead of a token.
	Cookie bool `json:"cookie"`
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
	var req setupRequest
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

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	// Cookie asks for the session as an http-only cookie instead of a token.
	Cookie bool `json:"cookie"`
}

// login exchanges email and password for a session token, or, for a person
// with a second factor, for the challenge that has to be completed first. The
// second shape carries no cookie and no token: nothing a client holds after it
// will authenticate anything.
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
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

type logoutRequest struct {
	// Everywhere revokes every session of the caller, not only this one.
	Everywhere bool `json:"everywhere"`
}

// logout revokes the calling token, or with {"everywhere": true} every
// token of the caller's principal, and clears the session cookie when that
// is how the caller arrived.
func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	var req logoutRequest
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

// me describes the calling principal.
func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	c, _ := auth.CallerFrom(r.Context())
	canCreateProjects, err := s.users.CanCreateProjects(r.Context(), c.Principal)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	res := MeResponse{
		Type:              c.Principal.Type,
		ID:                c.Principal.ID.String(),
		Name:              c.Name(),
		CanCreateProjects: canCreateProjects,
		AuthMethods:       c.Token.AuthMethods.Strings(),
		TokenExpiresAt:    httpx.NewTime(c.Token.ExpiresAt),
	}
	switch {
	case c.User != nil:
		res.Email, res.FirstName, res.LastName, res.DisplayName = c.User.Email, c.User.FirstName, c.User.LastName, c.User.DisplayName
		res.Locale = c.User.Locale
		res.PhotoURL = api.PhotoURL(c.User.ID, c.User.PhotoVersion)
		// The instance role answers "may I see the administration at all",
		// which every client asks straight after signing in.
		role, err := s.users.InstanceRole(r.Context(), c.User.ID)
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		res.InstanceRole = string(role)
	case c.Identity != nil:
		res.ClientID = c.Identity.ClientID.String()
	}
	httpx.JSON(w, http.StatusOK, res)
}

type changePasswordRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

// changePassword replaces the caller's password and revokes their other sessions.
func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var req changePasswordRequest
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
