package server

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/hearthkey/hearthkey-backend/internal/api"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/secrets"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

// queryFlag reads a boolean query parameter, which is spelled "true".
func queryFlag(r *http.Request, name string) bool { return r.URL.Query().Get(name) == "true" }

func (s *Server) listSecrets(w http.ResponseWriter, r *http.Request) {
	c, loc, ok := s.locate(w, r)
	if !ok {
		return
	}
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	path := r.URL.Query().Get("path")
	notePath(r.Context(), path)
	list, err := s.secrets.List(r.Context(), c, loc, path, queryFlag(r, "recursive"), r.URL.Query().Get("search"), page)
	switch {
	case model.IsKeyError(err), errors.Is(err, model.ErrPathTooLong), errors.Is(err, model.ErrFolderTooDeep):
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	hidden := func(sec store.SecretInfo) bool { return c.Hides(loc, sec.Address()) }
	httpx.JSON(w, http.StatusOK, api.NewSecretListResponse(list, hidden))
}

// secretAddress extracts the address from a …/secrets/* route: the folder
// path and the key, which is the last segment. The wildcard is taken raw so
// that the trailing "/versions" sub-resource is recognised only when the
// slash before it is literal, which keeps a secret whose key is "versions"
// reachable as …/secrets/a%2Fversions; everything else is percent-decoded
// before the address is split.
func secretAddress(r *http.Request) (addr model.Address, versions bool, err error) {
	raw := chi.URLParam(r, "*")
	if strings.HasSuffix(raw, "/versions") {
		raw, versions = strings.TrimSuffix(raw, "/versions"), true
	}
	decoded, err := url.PathUnescape(raw)
	if err != nil {
		return model.Address{}, false, errPathInvalid
	}
	if addr, err = model.ParseAddress(decoded); err != nil {
		return model.Address{}, false, err
	}
	noteAddress(r.Context(), addr)
	return addr, versions, nil
}

// secretByKey dispatches GET …/secrets/* and GET …/secrets/*/versions.
func (s *Server) secretByKey(w http.ResponseWriter, r *http.Request) {
	c, loc, ok := s.locate(w, r)
	if !ok {
		return
	}
	addr, versions, err := secretAddress(r)
	if err != nil {
		httpx.Fail(w, http.StatusNotFound, secrets.ErrNotFound)
		return
	}
	if versions {
		s.secretVersions(w, r, c, loc, addr)
		return
	}
	version := 0
	if q := r.URL.Query().Get("version"); q != "" {
		if version, err = strconv.Atoi(q); err != nil || version < 1 {
			httpx.Fail(w, http.StatusBadRequest, secrets.ErrInvalidVersion)
			return
		}
	}
	v, err := s.secrets.Get(r.Context(), c, loc, addr, version)
	switch {
	case errors.Is(err, secrets.ErrNotFound):
		httpx.Fail(w, http.StatusNotFound, err)
	case err != nil:
		s.internalError(w, r, err)
	default:
		httpx.JSON(w, http.StatusOK, api.NewSecretValueResponse(v))
	}
}

func (s *Server) secretVersions(w http.ResponseWriter, r *http.Request, c secrets.Caller, loc secrets.Location, addr model.Address) {
	sec, versions, err := s.secrets.Versions(r.Context(), c, loc, addr)
	switch {
	case errors.Is(err, secrets.ErrNotFound):
		httpx.Fail(w, http.StatusNotFound, err)
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewSecretVersionsResponse(sec, versions))
}

func (s *Server) putSecret(w http.ResponseWriter, r *http.Request) {
	c, loc, ok := s.locate(w, r)
	if !ok {
		return
	}
	addr, versions, err := secretAddress(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	if versions {
		httpx.Fail(w, http.StatusMethodNotAllowed, errVersionsReadOnly)
		return
	}
	var req api.PutSecretRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	if req.Value == nil {
		httpx.Fail(w, http.StatusBadRequest, errValueRequired)
		return
	}
	res, err := s.secrets.Put(r.Context(), c, loc, addr, secrets.PutInput{
		Value: *req.Value, Comment: req.Comment, Acknowledge: req.AcknowledgeWarnings, CreateFolders: req.CreateFolders, Add: req.Add,
	})
	switch {
	case errors.Is(err, authz.ErrPermissionDenied):
		httpx.Fail(w, http.StatusForbidden, err)
	case errors.Is(err, secrets.ErrFolderNotFound):
		httpx.Fail(w, http.StatusNotFound, err)
	case errors.Is(err, secrets.ErrSecretExists):
		httpx.Fail(w, http.StatusConflict, err)
	case errors.Is(err, secrets.ErrAcknowledgementRequired):
		// The one params entry that is a list: the warnings the caller has
		// to acknowledge, each shaped like an error body.
		httpx.Fail(w, http.StatusBadRequest, secrets.ErrAcknowledgementRequired.With(map[string]any{"warnings": api.NewErrorBodies(res.Warnings)}))
	case errors.Is(err, model.ErrValueTooLarge), errors.Is(err, model.ErrValueNotUTF8), model.IsKeyError(err):
		httpx.Fail(w, http.StatusBadRequest, err)
	case err != nil:
		s.internalError(w, r, err)
	default:
		for _, warning := range res.Warnings {
			s.log.Warn("secret key check", "code", warning.Code, "key", addr.Key)
		}
		status := http.StatusOK
		if res.Created {
			status = http.StatusCreated
		}
		httpx.JSON(w, status, api.NewPutSecretResponse(res, c.Hides(loc, addr)))
	}
}

func (s *Server) deleteSecret(w http.ResponseWriter, r *http.Request) {
	c, loc, ok := s.locate(w, r)
	if !ok {
		return
	}
	addr, versions, err := secretAddress(r)
	if err != nil || versions {
		httpx.Fail(w, http.StatusNotFound, secrets.ErrNotFound)
		return
	}
	err = s.secrets.Delete(r.Context(), c, loc, addr)
	switch {
	case errors.Is(err, authz.ErrPermissionDenied):
		httpx.Fail(w, http.StatusForbidden, err)
	case errors.Is(err, secrets.ErrNotFound):
		httpx.Fail(w, http.StatusNotFound, err)
	case err != nil:
		s.internalError(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) moveSecrets(w http.ResponseWriter, r *http.Request) {
	c, loc, ok := s.locate(w, r)
	if !ok {
		return
	}
	var req api.MoveSecretsRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	notePath(r.Context(), req.From)
	moved, err := s.secrets.MoveSecrets(r.Context(), c, loc, req.From, req.To, req.Keys)
	switch {
	case errors.Is(err, authz.ErrPermissionDenied):
		httpx.Fail(w, http.StatusForbidden, err)
	case errors.Is(err, secrets.ErrFolderNotFound), errors.Is(err, secrets.ErrNotFound):
		httpx.Fail(w, http.StatusNotFound, err)
	case errors.Is(err, secrets.ErrSecretExists):
		httpx.Fail(w, http.StatusConflict, err)
	case model.IsKeyError(err), errors.Is(err, model.ErrPathTooLong), errors.Is(err, model.ErrFolderTooDeep):
		httpx.Fail(w, http.StatusBadRequest, err)
	case err != nil:
		s.internalError(w, r, err)
	default:
		httpx.JSON(w, http.StatusOK, api.MoveSecretsResponse{Moved: moved})
	}
}

func (s *Server) exportSecrets(w http.ResponseWriter, r *http.Request) {
	c, loc, ok := s.locate(w, r)
	if !ok {
		return
	}
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	var req api.ExportSecretsRequest
	if r.ContentLength != 0 {
		if err := httpx.Decode(r, &req); err != nil {
			httpx.Fail(w, http.StatusBadRequest, err)
			return
		}
	}
	if len(req.Paths) > MaxExportPaths {
		httpx.Fail(w, http.StatusBadRequest, errTooManyPaths)
		return
	}
	values, err := s.secrets.Export(r.Context(), c, loc, req.Paths, req.Recursive, page)
	switch {
	case model.IsKeyError(err), errors.Is(err, model.ErrPathTooLong), errors.Is(err, model.ErrFolderTooDeep):
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewExportSecretsResponse(values))
}

// secretsOverview answers GET /projects/{project}/secrets:overview: which
// keys and child folders exist in which environments of the project under
// ?path=, without loading any value. It needs only membership of the
// project — no flat permission, unlike require — because access is judged
// per environment, by secrets:describeSecret, exactly as the grid itself
// says: an environment the caller may describe nothing in at the path comes
// back with access: false and nil cells rather than the route refusing
// outright. It pages like a list, the child folders by name and then the
// keys by key; ?search= narrows both and ?env= the keys.
func (s *Server) secretsOverview(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authorize(w, r)
	if !ok {
		return
	}
	environments, err := s.projects.ListEnvironments(r.Context(), p.project.ID.String())
	if s.projectError(w, r, err) {
		return
	}
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	query := r.URL.Query()
	path := query.Get("path")
	notePath(r.Context(), path)
	// ?env= is repeatable; absent, empty or naming no environment of the
	// project, it narrows nothing.
	q := secrets.OverviewFilter{Search: query.Get("search"), Environments: query["env"]}
	overview, err := s.secrets.Overview(r.Context(), p.project.ID, environments,
		projectAccess(p.rules).Folders.Read, overviewScope(p.rules), path, q, page)
	switch {
	case model.IsKeyError(err), errors.Is(err, model.ErrPathTooLong), errors.Is(err, model.ErrFolderTooDeep):
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewOverviewResponse(overview))
}
