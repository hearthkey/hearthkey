package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
)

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
	// AuthMethods is empty until TB-07 records how each session signed in.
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
		AuthMethods: []string{},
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
