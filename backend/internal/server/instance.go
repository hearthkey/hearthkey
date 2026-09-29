package server

import (
	"errors"
	"net/http"

	"github.com/hearthkey/hearthkey-backend/internal/api"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
)

// What an administrator decides about the instance itself. There is one route
// pair, because there are few settings and a client reads them together: the
// policy on second factors, the built-in roles no project offers, and the two
// counts that let a client say what a change would mean before it is made.

// subjectSettings is what a refusal on these routes names. It is not a
// permission-document subject — no role grants or forbids it, and nothing in
// internal/authz evaluates it — only the word a client shows for what the
// caller was short of, as member and groups are on the other instance routes.
const subjectSettings = authz.Subject("settings")

// getInstanceSettings answers with the settings. ?for=off|admins|everyone
// scopes usersWithoutMfa to the people that level of the policy would apply
// to, which is what a client shows before turning it on.
func (s *Server) getInstanceSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.users.InstanceSettings(r.Context(), r.URL.Query().Get("for"))
	if s.settingsError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewInstanceSettingsResponse(settings))
}

// patchInstanceSettings writes what the request names and answers with the
// settings as they now stand, unscoped.
func (s *Server) patchInstanceSettings(w http.ResponseWriter, r *http.Request) {
	var req api.PatchInstanceSettingsRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	if req.RequireMFA == nil && req.HiddenBuiltInRoles == nil {
		httpx.Fail(w, http.StatusBadRequest, errNothingToChange)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	settings, err := s.users.UpdateInstanceSettings(r.Context(), c, auth.SettingsPatch{
		RequireMFA: req.RequireMFA, HiddenBuiltInRoles: req.HiddenBuiltInRoles,
	})
	if s.settingsError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewInstanceSettingsResponse(settings))
}

// resetUserMFA takes every factor away from somebody who has lost them all,
// revokes what those factors held open and tells them it happened.
func (s *Server) resetUserMFA(w http.ResponseWriter, r *http.Request) {
	id, ok := s.userID(w, r)
	if !ok {
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	if s.userError(w, r, s.users.ResetMFA(r.Context(), c, id)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// settingsError writes the response for a settings error and reports whether
// it did. A value this server does not have is a bad request, as every other
// validation failure is.
func (s *Server) settingsError(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, auth.ErrSettingInvalid), errors.Is(err, authz.ErrRoleCannotBeHidden):
		httpx.Fail(w, http.StatusBadRequest, err)
	default:
		return s.userError(w, r, err)
	}
	return true
}
