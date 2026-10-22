package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	eeorgs "github.com/hearthkey/hearthkey/backend/ee/organizations"
	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/server"
)

// An organization's guardrails are part of its policy: read with policy: read,
// changed with policy: edit. Writing and editing one needs organizations on;
// deleting one never does.

// mountGuardrails mounts the guardrail routes.
func (h *handlers) mountGuardrails(r chi.Router) {
	const gs = "/organizations/{org}/guardrails"
	r.Get(gs, h.listGuardrails)
	r.Post(gs, h.createGuardrail)
	r.Get(gs+"/{slug}", h.getGuardrail)
	r.Patch(gs+"/{slug}", h.patchGuardrail)
	r.Delete(gs+"/{slug}", h.deleteGuardrail)
}

func guardrailResponse(g eeorgs.Guardrail) api.GuardrailResponse {
	return api.NewGuardrailResponse(g.Guardrail, g.Permissions, g.CreatedBy)
}

func (h *handlers) listGuardrails(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	_, a, ok := h.access(w, r)
	if !ok {
		return
	}
	list, err := h.orgs.Guardrails(r.Context(), a, r.URL.Query().Get("search"), page)
	if h.fail(w, r, err) {
		return
	}
	res := api.GuardrailListResponse{Guardrails: make([]api.GuardrailResponse, 0, len(list.Rows)), PageInfo: list.Info()}
	for _, g := range list.Rows {
		res.Guardrails = append(res.Guardrails, guardrailResponse(g))
	}
	httpx.JSON(w, http.StatusOK, res)
}

func (h *handlers) getGuardrail(w http.ResponseWriter, r *http.Request) {
	_, a, ok := h.access(w, r)
	if !ok {
		return
	}
	g, err := h.orgs.Guardrail(r.Context(), a, chi.URLParam(r, "slug"))
	if h.fail(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, guardrailResponse(g))
}

func guardrailInput(req api.GuardrailRequest) eeorgs.GuardrailInput {
	return eeorgs.GuardrailInput{
		Slug: req.Slug, Name: req.Name, Description: req.Description, AppliesTo: req.AppliesTo, Permissions: req.Permissions,
	}
}

func (h *handlers) createGuardrail(w http.ResponseWriter, r *http.Request) {
	var req api.GuardrailRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, a, ok := h.access(w, r)
	if !ok {
		return
	}
	g, err := h.orgs.CreateGuardrail(r.Context(), c, a, guardrailInput(req))
	if h.fail(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusCreated, guardrailResponse(g))
}

func (h *handlers) patchGuardrail(w http.ResponseWriter, r *http.Request) {
	var req api.GuardrailRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, a, ok := h.access(w, r)
	if !ok || h.fail(w, r, a.Standing.Require(authz.SubjectPolicy, authz.ActionEdit)) {
		return
	}
	if req.Slug == nil && req.Name == nil && req.Description == nil && req.AppliesTo == nil && req.Permissions == nil {
		httpx.Fail(w, http.StatusBadRequest, server.ErrNothingToChange)
		return
	}
	g, err := h.orgs.UpdateGuardrail(r.Context(), c, a, chi.URLParam(r, "slug"), guardrailInput(req))
	if h.fail(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, guardrailResponse(g))
}

func (h *handlers) deleteGuardrail(w http.ResponseWriter, r *http.Request) {
	c, a, ok := h.access(w, r)
	if !ok {
		return
	}
	if h.fail(w, r, h.orgs.DeleteGuardrail(r.Context(), c, a, chi.URLParam(r, "slug"))) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
