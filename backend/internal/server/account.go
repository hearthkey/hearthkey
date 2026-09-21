package server

import (
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

// AccountResponse is returned by GET and PATCH /account: the caller's own
// record, the language they chose, the address they are waiting to confirm,
// and what they can reach.
type AccountResponse struct {
	User   AdminUserResponse `json:"user"`
	Locale *string           `json:"locale"`
	// PendingEmail is null unless a change is waiting to be confirmed; until
	// it is, the address in User is still theirs.
	PendingEmail      *PendingEmailResponse `json:"pendingEmail"`
	PasswordChangedAt *httpx.Time           `json:"passwordChangedAt"`
	// Groups is every group the caller is in and Projects every project they
	// belong to, with the roles they hold there. The page they fill is
	// read-only either way.
	Groups   []GroupRefResponse       `json:"groups"`
	Projects []AccountProjectResponse `json:"projects"`
}

// PendingEmailResponse is an address waiting to be confirmed.
type PendingEmailResponse struct {
	Email     string     `json:"email"`
	ExpiresAt httpx.Time `json:"expiresAt"`
}

// AccountProjectResponse is one project the caller can reach, with the roles
// they hold in it and where each comes from.
type AccountProjectResponse struct {
	ID        string                `json:"id"`
	Slug      string                `json:"slug"`
	Name      string                `json:"name"`
	ViaGroups []string              `json:"viaGroups"`
	Roles     []AccountRoleResponse `json:"roles"`
}

// AccountRoleResponse is one role assignment, with its expiry when it is
// temporary.
type AccountRoleResponse struct {
	Role                   string      `json:"role"`
	TemporaryAccessEndTime *httpx.Time `json:"temporaryAccessEndTime"`
}

func newAccountResponse(a auth.Account) AccountResponse {
	res := AccountResponse{
		User:              newAdminUserResponse(a.UserDetails),
		Locale:            a.Locale,
		PasswordChangedAt: httpx.NewTimePtr(a.PasswordChangedAt),
		Groups:            groupRefs(a.Groups),
		Projects:          []AccountProjectResponse{},
	}
	if a.PendingEmail != nil {
		res.PendingEmail = &PendingEmailResponse{
			Email: a.PendingEmail.Email, ExpiresAt: httpx.NewTime(a.PendingEmail.ExpiresAt),
		}
	}
	return res
}

type patchAccountRequest struct {
	FirstName   *string `json:"firstName"`
	LastName    *string `json:"lastName"`
	DisplayName *string `json:"displayName"`
	Locale      *string `json:"locale"`
}

// getAccount answers with the caller's own record and what they can reach.
func (s *Server) getAccount(w http.ResponseWriter, r *http.Request) {
	c, _ := auth.CallerFrom(r.Context())
	account, err := s.users.Account(r.Context(), c)
	if s.userError(w, r, err) {
		return
	}
	res := newAccountResponse(account)
	if !s.fillAccountProjects(w, r, c, &res) {
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}

// fillAccountProjects lists the projects the caller belongs to with the roles
// they hold in each, which is the read-only half of the account page. A
// temporary assignment carries the moment it runs out, so the page can say so.
func (s *Server) fillAccountProjects(w http.ResponseWriter, r *http.Request, c auth.Caller, res *AccountResponse) bool {
	mine, _, err := s.projects.List(r.Context(), store.ProjectFilter{MemberOf: &c.Principal}, httpx.Page{Limit: httpx.MaxLimit})
	if err != nil {
		s.internalError(w, r, err)
		return false
	}
	ids := make([]uuid.UUID, 0, len(mine))
	for _, p := range mine {
		ids = append(ids, p.ID)
	}
	roles, err := s.projects.RolesOf(r.Context(), c.Principal, ids)
	if err != nil {
		s.internalError(w, r, err)
		return false
	}
	for _, p := range mine {
		entry := AccountProjectResponse{
			ID: p.ID.String(), Slug: p.Slug, Name: p.Name,
			ViaGroups: []string{}, Roles: []AccountRoleResponse{},
		}
		standing := roles[p.ID]
		entry.ViaGroups = groupSlugs(standing.Groups)
		for _, role := range standing.Roles {
			entry.Roles = append(entry.Roles, AccountRoleResponse{
				Role: string(role), TemporaryAccessEndTime: httpx.NewTimePtr(endsAt(standing, role)),
			})
		}
		res.Projects = append(res.Projects, entry)
	}
	return true
}

// endsAt is when a role somebody holds runs out, nil when it does not. A role
// held twice — their own and a group's — runs until the last of them ends, and
// one that does not expire ends never.
func endsAt(standing authz.Standing, role authz.RoleSlug) *time.Time {
	var latest *time.Time
	for _, g := range standing.RoleGrants {
		if g.Slug != role {
			continue
		}
		if g.EndsAt == nil {
			return nil
		}
		if latest == nil || g.EndsAt.After(*latest) {
			latest = g.EndsAt
		}
	}
	return latest
}

// patchAccount changes the caller's names, display name or language. An
// empty display name or locale clears it.
func (s *Server) patchAccount(w http.ResponseWriter, r *http.Request) {
	var req patchAccountRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	if req.FirstName == nil && req.LastName == nil && req.DisplayName == nil && req.Locale == nil {
		httpx.Fail(w, http.StatusBadRequest, errNothingToChange)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	account, err := s.users.UpdateAccount(r.Context(), c, auth.AccountPatch{
		FirstName: req.FirstName, LastName: req.LastName, DisplayName: req.DisplayName, Locale: req.Locale,
	})
	if s.userError(w, r, err) {
		return
	}
	res := newAccountResponse(account)
	if !s.fillAccountProjects(w, r, c, &res) {
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}

// PendingEmailChangeResponse is returned by POST /account/email: the address
// now waiting to be confirmed. Until it is, nothing has changed.
type PendingEmailChangeResponse struct {
	PendingEmail PendingEmailResponse `json:"pendingEmail"`
}

type startEmailChangeRequest struct {
	NewEmail        string `json:"newEmail"`
	CurrentPassword string `json:"currentPassword"`
}

type confirmEmailChangeRequest struct {
	Token string `json:"token"`
}

// startEmailChange sends a confirmation link to a new address and a notice to
// the old one. 409 mail_not_configured where there is no relay: an
// administrator changes the address instead.
func (s *Server) startEmailChange(w http.ResponseWriter, r *http.Request) {
	var req startEmailChangeRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	pending, err := s.users.StartEmailChange(r.Context(), c, req.NewEmail, req.CurrentPassword, s.clientAddr(r))
	var limited *auth.RateLimitedError
	switch {
	case errors.As(err, &limited):
		rateLimited(w, retryAfterSeconds(limited.RetryAfter))
	case errors.Is(err, auth.ErrInvalidCredentials):
		httpx.Fail(w, http.StatusUnauthorized, errCurrentPasswordWrong)
	case err != nil:
		s.userError(w, r, err)
	default:
		httpx.JSON(w, http.StatusAccepted, PendingEmailChangeResponse{PendingEmail: PendingEmailResponse{
			Email: pending.Email, ExpiresAt: httpx.NewTime(pending.ExpiresAt),
		}})
	}
}

// confirmEmailChange spends the link. The token in the body is the whole
// credential, as it is for an invitation or a reset, so the route is outside
// requireAuth: the person may be reading the message anywhere.
func (s *Server) confirmEmailChange(w http.ResponseWriter, r *http.Request) {
	var req confirmEmailChangeRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	if s.userError(w, r, s.users.ConfirmEmailChange(r.Context(), req.Token)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// cancelEmailChange withdraws an outstanding request. Having none answers the
// same way, so the control can always be offered.
func (s *Server) cancelEmailChange(w http.ResponseWriter, r *http.Request) {
	c, _ := auth.CallerFrom(r.Context())
	if s.userError(w, r, s.users.CancelEmailChange(r.Context(), c)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// SessionResponseItem is one row of GET /account/sessions. It carries the
// token row's id and what the login looked like, and nothing derived from the
// token: the server holds only its SHA-256, and that never leaves either.
type SessionResponseItem struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	// Label describes a CLI session; empty for a browser one.
	Label       string `json:"label"`
	UserAgent   string `json:"userAgent"`
	CreatedFrom string `json:"createdFrom"`
	// AuthMethods is how this session signed in: "pwd", and whatever second
	// step went with it. Empty only for a login request nobody has approved
	// yet, which is not a session.
	AuthMethods []string `json:"authMethods"`
	// Current marks the session this request came in on; Pending marks a CLI
	// login nobody has approved yet, which is denied rather than revoked.
	Current    bool        `json:"current"`
	Pending    bool        `json:"pending"`
	CreatedAt  httpx.Time  `json:"createdAt"`
	LastUsedAt *httpx.Time `json:"lastUsedAt"`
	ExpiresAt  httpx.Time  `json:"expiresAt"`
}

// SessionListResponse is returned by GET /account/sessions.
type SessionListResponse struct {
	Sessions []SessionResponseItem `json:"sessions"`
}

// RevokedSessionsResponse is returned by POST /account/sessions:revoke-others.
type RevokedSessionsResponse struct {
	Revoked int64 `json:"revoked"`
}

func newSessionResponseItem(s auth.SessionInfo) SessionResponseItem {
	return SessionResponseItem{
		ID: s.ID.String(), Kind: string(s.Kind), Label: s.Label,
		UserAgent: s.UserAgent, CreatedFrom: s.CreatedFrom,
		AuthMethods: s.AuthMethods.Strings(),
		Current:     s.Current, Pending: s.Pending,
		CreatedAt: httpx.NewTime(s.CreatedAt), LastUsedAt: httpx.NewTimePtr(s.LastUsedAt),
		ExpiresAt: httpx.NewTime(s.ExpiresAt),
	}
}

// listSessions answers with every live session of the caller, plus the CLI
// login requests still waiting for a decision.
func (s *Server) listSessions(w http.ResponseWriter, r *http.Request) {
	c, _ := auth.CallerFrom(r.Context())
	list, err := s.users.Sessions(r.Context(), c)
	if s.userError(w, r, err) {
		return
	}
	res := SessionListResponse{Sessions: make([]SessionResponseItem, 0, len(list))}
	for _, info := range list {
		res.Sessions = append(res.Sessions, newSessionResponseItem(info))
	}
	httpx.JSON(w, http.StatusOK, res)
}

// revokeSession signs one session out. Revoking the calling one clears the
// cookie it arrived on, so the browser is not left holding a dead session.
func (s *Server) revokeSession(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		// An id that is not a UUID is the same answer as one that is not
		// theirs: nobody learns which sessions exist.
		httpx.Fail(w, http.StatusNotFound, auth.ErrSessionNotFound)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	if s.userError(w, r, s.users.RevokeSession(r.Context(), c, id)) {
		return
	}
	if id == c.Token.ID && authenticatedByCookie(r.Context()) {
		clearSessionCookie(w, r)
	}
	w.WriteHeader(http.StatusNoContent)
}

// revokeOtherSessions signs out everywhere else, keeping this session.
func (s *Server) revokeOtherSessions(w http.ResponseWriter, r *http.Request) {
	c, _ := auth.CallerFrom(r.Context())
	revoked, err := s.users.RevokeOtherSessions(r.Context(), c)
	if s.userError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, RevokedSessionsResponse{Revoked: revoked})
}
