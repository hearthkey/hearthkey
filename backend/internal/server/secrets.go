package server

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/secrets"
)

// SecretResponse is a secret without its value.
type SecretResponse struct {
	Key       string     `json:"key"`
	Comment   string     `json:"comment"`
	Version   int        `json:"version"`
	CreatedAt httpx.Time `json:"createdAt"`
	UpdatedAt httpx.Time `json:"updatedAt"`
}

func newSecretResponse(s model.Secret) SecretResponse {
	return SecretResponse{Key: s.Key, Comment: s.Comment, Version: s.CurrentVersion,
		CreatedAt: httpx.NewTime(s.CreatedAt), UpdatedAt: httpx.NewTime(s.UpdatedAt)}
}

// PutSecretResponse is returned by PUT …/secrets/{key}: the secret, plus the
// key checks that fired at warn level under the server's policy, in the
// same shape as an error body.
type PutSecretResponse struct {
	SecretResponse
	Warnings []httpx.ErrorBody `json:"warnings,omitempty"`
}

func newPutSecretResponse(res secrets.PutResult) PutSecretResponse {
	return PutSecretResponse{SecretResponse: newSecretResponse(res.Secret), Warnings: warningBodies(res.Warnings)}
}

// warningBodies renders warn-level findings the way an error body is
// rendered, so a client words them from the same code table.
func warningBodies(warnings []*apierr.Error) []httpx.ErrorBody {
	var out []httpx.ErrorBody
	for _, w := range warnings {
		out = append(out, httpx.ErrorBody{Code: w.Code, Message: w.Error(), Params: w.Params})
	}
	return out
}

// SecretListResponse is returned by GET …/secrets.
type SecretListResponse struct {
	Secrets    []SecretResponse `json:"secrets"`
	NextCursor *string          `json:"nextCursor"`
}

// SecretValueResponse is a secret with the value of one version.
type SecretValueResponse struct {
	Key     string `json:"key"`
	Value   string `json:"value"`
	Comment string `json:"comment"`
	// Version is the version whose value this is; CurrentVersion the newest.
	Version        int             `json:"version"`
	CurrentVersion int             `json:"currentVersion"`
	CreatedBy      model.Principal `json:"createdBy"`
	CreatedAt      httpx.Time      `json:"createdAt"`
	UpdatedAt      httpx.Time      `json:"updatedAt"`
	VersionAt      httpx.Time      `json:"versionAt"`
}

func newSecretValueResponse(v secrets.Value) SecretValueResponse {
	return SecretValueResponse{
		Key: v.Secret.Key, Value: v.Value, Comment: v.Secret.Comment,
		Version: v.Version.Version, CurrentVersion: v.Secret.CurrentVersion, CreatedBy: v.Version.CreatedBy,
		CreatedAt: httpx.NewTime(v.Secret.CreatedAt), UpdatedAt: httpx.NewTime(v.Secret.UpdatedAt), VersionAt: httpx.NewTime(v.Version.CreatedAt),
	}
}

// SecretVersionResponse is one history entry: who and when, no value.
type SecretVersionResponse struct {
	Version       int             `json:"version"`
	CreatedBy     model.Principal `json:"createdBy"`
	CreatedByName string          `json:"createdByName"`
	CreatedAt     httpx.Time      `json:"createdAt"`
}

// SecretVersionsResponse is returned by GET …/secrets/{key}/versions.
type SecretVersionsResponse struct {
	Key            string                  `json:"key"`
	CurrentVersion int                     `json:"currentVersion"`
	Versions       []SecretVersionResponse `json:"versions"`
}

// ExportRequest selects secrets by key prefix; no prefixes means everything
// readable in the environment.
type ExportRequest struct {
	Prefixes []string `json:"prefixes"`
}

// ExportResponse is returned by POST …/secrets:export.
type ExportResponse struct {
	Secrets    []SecretValueResponse `json:"secrets"`
	NextCursor *string               `json:"nextCursor"`
}

type putSecretRequest struct {
	Value   *string `json:"value"`
	Comment *string `json:"comment"`
	// AcknowledgeWarnings accepts the warn-level key checks a previous
	// attempt answered with key_acknowledgement_required.
	AcknowledgeWarnings bool `json:"acknowledgeWarnings"`
}

// locate turns the {project} and {env} segments into the rows behind them
// and notes them for the request log. It writes the response and returns
// false when either is unknown, so a caller cannot tell an environment it
// may not see from one that does not exist.
func (s *Server) locate(w http.ResponseWriter, r *http.Request) (secrets.Location, bool) {
	project, env, err := s.projects.Locate(r.Context(), chi.URLParam(r, "project"), chi.URLParam(r, "env"))
	if s.projectError(w, r, err) {
		return secrets.Location{}, false
	}
	noteProject(r.Context(), project.Slug, env.Slug)
	return secrets.Location{ProjectID: project.ID, EnvironmentID: env.ID, Environment: env.Slug}, true
}

func (s *Server) listSecrets(w http.ResponseWriter, r *http.Request) {
	loc, ok := s.locate(w, r)
	if !ok {
		return
	}
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	list, next, err := s.secrets.List(r.Context(), c, loc, r.URL.Query().Get("prefix"), page)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	res := SecretListResponse{Secrets: make([]SecretResponse, 0, len(list)), NextCursor: httpx.Cursor(next)}
	for _, sec := range list {
		res.Secrets = append(res.Secrets, newSecretResponse(sec))
	}
	httpx.JSON(w, http.StatusOK, res)
}

// secretKey extracts the key from a …/secrets/* route. The wildcard is taken
// raw so a client can percent-encode a slash; the trailing "/versions"
// sub-resource is recognised only when the slash before it is literal, which
// keeps a key whose last segment is "versions" reachable as
// …/secrets/parent%2Fversions.
func secretKey(r *http.Request) (key string, versions bool, err error) {
	raw := chi.URLParam(r, "*")
	if strings.HasSuffix(raw, "/versions") {
		raw, versions = strings.TrimSuffix(raw, "/versions"), true
	}
	key, err = url.PathUnescape(raw)
	if err != nil {
		return "", false, errPathInvalid
	}
	if err := model.CheckKey(key); err != nil {
		return "", false, err
	}
	noteKey(r.Context(), key)
	return key, versions, nil
}

// secretByKey dispatches GET …/secrets/{key} and GET …/secrets/{key}/versions.
func (s *Server) secretByKey(w http.ResponseWriter, r *http.Request) {
	loc, ok := s.locate(w, r)
	if !ok {
		return
	}
	key, versions, err := secretKey(r)
	if err != nil {
		httpx.Fail(w, http.StatusNotFound, secrets.ErrNotFound)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	if versions {
		s.secretVersions(w, r, c, loc, key)
		return
	}
	version := 0
	if q := r.URL.Query().Get("version"); q != "" {
		if version, err = strconv.Atoi(q); err != nil || version < 1 {
			httpx.Fail(w, http.StatusBadRequest, secrets.ErrInvalidVersion)
			return
		}
	}
	v, err := s.secrets.Get(r.Context(), c, loc, key, version)
	switch {
	case errors.Is(err, secrets.ErrNotFound):
		httpx.Fail(w, http.StatusNotFound, err)
	case err != nil:
		s.internalError(w, r, err)
	default:
		httpx.JSON(w, http.StatusOK, newSecretValueResponse(v))
	}
}

func (s *Server) secretVersions(w http.ResponseWriter, r *http.Request, c auth.Caller, loc secrets.Location, key string) {
	sec, versions, err := s.secrets.Versions(r.Context(), c, loc, key)
	switch {
	case errors.Is(err, secrets.ErrNotFound):
		httpx.Fail(w, http.StatusNotFound, err)
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	res := SecretVersionsResponse{Key: sec.Key, CurrentVersion: sec.CurrentVersion, Versions: make([]SecretVersionResponse, 0, len(versions))}
	for _, v := range versions {
		res.Versions = append(res.Versions, SecretVersionResponse{Version: v.Version, CreatedBy: v.CreatedBy, CreatedByName: v.CreatedByName, CreatedAt: httpx.NewTime(v.CreatedAt)})
	}
	httpx.JSON(w, http.StatusOK, res)
}

func (s *Server) putSecret(w http.ResponseWriter, r *http.Request) {
	loc, ok := s.locate(w, r)
	if !ok {
		return
	}
	key, versions, err := secretKey(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	if versions {
		httpx.Fail(w, http.StatusMethodNotAllowed, errVersionsReadOnly)
		return
	}
	var req putSecretRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	if req.Value == nil {
		httpx.Fail(w, http.StatusBadRequest, errValueRequired)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	res, err := s.secrets.Put(r.Context(), c, loc, key, *req.Value, req.Comment, req.AcknowledgeWarnings)
	switch {
	case errors.Is(err, secrets.ErrForbidden):
		httpx.Fail(w, http.StatusForbidden, err)
	case errors.Is(err, secrets.ErrAcknowledgementRequired):
		// The one params entry that is a list: the warnings the caller has
		// to acknowledge, each shaped like an error body.
		httpx.Fail(w, http.StatusBadRequest, secrets.ErrAcknowledgementRequired.With(map[string]any{"warnings": warningBodies(res.Warnings)}))
	case errors.Is(err, model.ErrValueTooLarge), errors.Is(err, model.ErrValueNotUTF8), model.IsKeyError(err):
		httpx.Fail(w, http.StatusBadRequest, err)
	case err != nil:
		s.internalError(w, r, err)
	default:
		for _, warning := range res.Warnings {
			s.log.Warn("secret key check", "code", warning.Code, "key", key)
		}
		status := http.StatusOK
		if res.Created {
			status = http.StatusCreated
		}
		httpx.JSON(w, status, newPutSecretResponse(res))
	}
}

func (s *Server) deleteSecret(w http.ResponseWriter, r *http.Request) {
	loc, ok := s.locate(w, r)
	if !ok {
		return
	}
	key, versions, err := secretKey(r)
	if err != nil || versions {
		httpx.Fail(w, http.StatusNotFound, secrets.ErrNotFound)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	err = s.secrets.Delete(r.Context(), c, loc, key)
	switch {
	case errors.Is(err, secrets.ErrForbidden):
		httpx.Fail(w, http.StatusForbidden, err)
	case errors.Is(err, secrets.ErrNotFound):
		httpx.Fail(w, http.StatusNotFound, err)
	case err != nil:
		s.internalError(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) exportSecrets(w http.ResponseWriter, r *http.Request) {
	loc, ok := s.locate(w, r)
	if !ok {
		return
	}
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	var req ExportRequest
	if r.ContentLength != 0 {
		if err := httpx.Decode(r, &req); err != nil {
			httpx.Fail(w, http.StatusBadRequest, err)
			return
		}
	}
	if len(req.Prefixes) > MaxExportPrefixes {
		httpx.Fail(w, http.StatusBadRequest, errTooManyPrefixes)
		return
	}
	for _, p := range req.Prefixes {
		if len(p) > model.MaxKeyLength {
			httpx.Fail(w, http.StatusBadRequest, errPrefixTooLong)
			return
		}
	}
	c, _ := auth.CallerFrom(r.Context())
	values, next, err := s.secrets.Export(r.Context(), c, loc, req.Prefixes, page)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	res := ExportResponse{Secrets: make([]SecretValueResponse, 0, len(values)), NextCursor: httpx.Cursor(next)}
	for _, v := range values {
		res.Secrets = append(res.Secrets, newSecretValueResponse(v))
	}
	httpx.JSON(w, http.StatusOK, res)
}
