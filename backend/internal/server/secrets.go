package server

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/secrets"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

// SecretResponse is a secret without its value: where it lives, what it is
// called, and who last wrote it.
type SecretResponse struct {
	ID   uuid.UUID `json:"id"`
	Key  string    `json:"key"`
	Path string    `json:"path"`
	// Comment is Infisical's note field on a secret.
	Comment string `json:"comment"`
	Version int    `json:"version"`
	// SecretValueHidden says the caller may describe the secret but not read
	// its value: they hold describeSecret on it and not readValue.
	SecretValueHidden bool            `json:"secretValueHidden"`
	UpdatedBy         model.Principal `json:"updatedBy"`
	UpdatedByName     string          `json:"updatedByName"`
	CreatedAt         httpx.Time      `json:"createdAt"`
	UpdatedAt         httpx.Time      `json:"updatedAt"`
}

func newSecretResponse(s store.SecretInfo, hidden bool) SecretResponse {
	return SecretResponse{ID: s.ID, Key: s.Key, Path: s.Path, Comment: s.Comment, Version: s.CurrentVersion,
		SecretValueHidden: hidden, UpdatedBy: s.UpdatedBy, UpdatedByName: s.UpdatedByName,
		CreatedAt: httpx.NewTime(s.CreatedAt), UpdatedAt: httpx.NewTime(s.UpdatedAt)}
}

// PutSecretResponse is returned by PUT …/secrets/*: the secret, the key
// checks that fired at warn level under the server's policy, in the same
// shape as an error body, and the folders the write had to create.
type PutSecretResponse struct {
	SecretResponse
	Warnings []httpx.ErrorBody `json:"warnings,omitempty"`
	// CreatedFolders are the paths createFolders had to create, outermost
	// first; an empty list when it created none.
	CreatedFolders []string `json:"createdFolders"`
}

func newPutSecretResponse(res secrets.PutResult, hidden bool) PutSecretResponse {
	created := make([]string, 0, len(res.CreatedFolders))
	for _, folder := range res.CreatedFolders {
		created = append(created, folder.Path)
	}
	return PutSecretResponse{SecretResponse: newSecretResponse(res.Secret, hidden), Warnings: warningBodies(res.Warnings), CreatedFolders: created}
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
	Secrets []SecretResponse `json:"secrets"`
	httpx.PageInfo
}

// SecretValueResponse is a secret with the value of one version.
type SecretValueResponse struct {
	ID   uuid.UUID `json:"id"`
	Key  string    `json:"key"`
	Path string    `json:"path"`
	// Value is absent when the caller may describe the secret but not read it,
	// which is what SecretValueHidden says; it is never an empty string
	// standing in for one they may not have.
	Value   *string `json:"value,omitempty"`
	Comment string  `json:"comment"`
	// Version is the version whose value this is; CurrentVersion the newest.
	Version           int             `json:"version"`
	CurrentVersion    int             `json:"currentVersion"`
	SecretValueHidden bool            `json:"secretValueHidden"`
	UpdatedBy         model.Principal `json:"updatedBy"`
	UpdatedByName     string          `json:"updatedByName"`
	// CreatedBy wrote the version that was read.
	CreatedBy model.Principal `json:"createdBy"`
	CreatedAt httpx.Time      `json:"createdAt"`
	UpdatedAt httpx.Time      `json:"updatedAt"`
	VersionAt httpx.Time      `json:"versionAt"`
}

func newSecretValueResponse(v secrets.Value) SecretValueResponse {
	var value *string
	if !v.Hidden {
		plain := v.Value
		value = &plain
	}
	return SecretValueResponse{
		ID: v.Secret.ID, Key: v.Secret.Key, Path: v.Secret.Path, Value: value, Comment: v.Secret.Comment,
		SecretValueHidden: v.Hidden,
		Version:           v.Version.Version, CurrentVersion: v.Secret.CurrentVersion,
		UpdatedBy: v.Secret.UpdatedBy, UpdatedByName: v.Secret.UpdatedByName, CreatedBy: v.Version.CreatedBy,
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

// SecretVersionsResponse is returned by GET …/secrets/*/versions.
type SecretVersionsResponse struct {
	Key            string                  `json:"key"`
	Path           string                  `json:"path"`
	CurrentVersion int                     `json:"currentVersion"`
	Versions       []SecretVersionResponse `json:"versions"`
}

// ExportRequest selects the folders to export: their secrets, and those of
// everything below them when recursive. No paths means every secret the
// caller may read in the environment. It pages on the query string, like
// every other listing, never in the body.
type ExportRequest struct {
	Paths     []string `json:"paths"`
	Recursive bool     `json:"recursive"`
}

// ExportSecretResponse is one row of an export: enough to write a dotenv
// file, and nothing else.
type ExportSecretResponse struct {
	Key     string `json:"key"`
	Path    string `json:"path"`
	Value   string `json:"value"`
	Version int    `json:"version"`
}

// ExportResponse is returned by POST …/secrets:export.
type ExportResponse struct {
	Secrets []ExportSecretResponse `json:"secrets"`
	httpx.PageInfo
}

// moveSecretsRequest names the keys to move and the two folders. Both must
// exist: a move creates neither.
type moveSecretsRequest struct {
	From string   `json:"from"`
	To   string   `json:"to"`
	Keys []string `json:"keys"`
}

// MoveSecretsResponse is returned by POST …/secrets:move.
type MoveSecretsResponse struct {
	Moved int `json:"moved"`
}

type putSecretRequest struct {
	Value   *string `json:"value"`
	Comment *string `json:"comment"`
	// AcknowledgeWarnings accepts the warn-level key checks a previous
	// attempt answered with key_acknowledgement_required.
	AcknowledgeWarnings bool `json:"acknowledgeWarnings"`
	// CreateFolders asks for the missing levels of the address to be
	// created with the write. False by default.
	CreateFolders bool `json:"createFolders"`
}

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
	res := SecretListResponse{Secrets: make([]SecretResponse, 0, len(list.Rows)), PageInfo: list.Info()}
	for _, sec := range list.Rows {
		res.Secrets = append(res.Secrets, newSecretResponse(sec, c.Hides(loc, sec.Address())))
	}
	httpx.JSON(w, http.StatusOK, res)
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
		httpx.JSON(w, http.StatusOK, newSecretValueResponse(v))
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
	res := SecretVersionsResponse{Key: sec.Key, Path: sec.Path, CurrentVersion: sec.CurrentVersion, Versions: make([]SecretVersionResponse, 0, len(versions))}
	for _, v := range versions {
		res.Versions = append(res.Versions, SecretVersionResponse{Version: v.Version, CreatedBy: v.CreatedBy, CreatedByName: v.CreatedByName, CreatedAt: httpx.NewTime(v.CreatedAt)})
	}
	httpx.JSON(w, http.StatusOK, res)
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
	var req putSecretRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	if req.Value == nil {
		httpx.Fail(w, http.StatusBadRequest, errValueRequired)
		return
	}
	res, err := s.secrets.Put(r.Context(), c, loc, addr, secrets.PutInput{
		Value: *req.Value, Comment: req.Comment, Acknowledge: req.AcknowledgeWarnings, CreateFolders: req.CreateFolders,
	})
	switch {
	case errors.Is(err, authz.ErrPermissionDenied):
		httpx.Fail(w, http.StatusForbidden, err)
	case errors.Is(err, secrets.ErrFolderNotFound):
		httpx.Fail(w, http.StatusNotFound, err)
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
			s.log.Warn("secret key check", "code", warning.Code, "key", addr.Key)
		}
		status := http.StatusOK
		if res.Created {
			status = http.StatusCreated
		}
		httpx.JSON(w, status, newPutSecretResponse(res, c.Hides(loc, addr)))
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
	var req moveSecretsRequest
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
		httpx.JSON(w, http.StatusOK, MoveSecretsResponse{Moved: moved})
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
	var req ExportRequest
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
	res := ExportResponse{Secrets: make([]ExportSecretResponse, 0, len(values.Rows)), PageInfo: values.Info()}
	for _, v := range values.Rows {
		res.Secrets = append(res.Secrets, ExportSecretResponse{Key: v.Secret.Key, Path: v.Secret.Path, Value: v.Value, Version: v.Version.Version})
	}
	httpx.JSON(w, http.StatusOK, res)
}

// OverviewEnvironmentResponse is one column of GET
// /projects/{project}/secrets:overview: an environment of the project, and
// whether the caller may describe anything at the path there at all.
type OverviewEnvironmentResponse struct {
	Slug   string `json:"slug"`
	Name   string `json:"name"`
	Access bool   `json:"access"`
}

// OverviewFolderResponse is one child folder row of the grid: which folder,
// and how many secrets directly inside it the caller may describe, by
// environment slug, nil where that environment's Access is false.
type OverviewFolderResponse struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Counts      map[string]*int `json:"counts"`
}

// OverviewKeyResponse is one key row of the grid: whether the key lives
// directly at the path, by environment slug, nil where that environment's
// Access is false.
type OverviewKeyResponse struct {
	Key     string           `json:"key"`
	Present map[string]*bool `json:"present"`
}

// OverviewResponse is returned by GET /projects/{project}/secrets:overview,
// exactly P2 §2's shape with §9's paging: this page's folder and key rows,
// how many of each match across every page, and their sum as totalCount.
type OverviewResponse struct {
	Path         string                        `json:"path"`
	Environments []OverviewEnvironmentResponse `json:"environments"`
	Folders      []OverviewFolderResponse      `json:"folders"`
	Keys         []OverviewKeyResponse         `json:"keys"`
	FolderCount  int                           `json:"folderCount"`
	KeyCount     int                           `json:"keyCount"`
	httpx.PageInfo
}

func newOverviewResponse(o secrets.Overview) OverviewResponse {
	res := OverviewResponse{
		Path:         o.Path,
		Environments: make([]OverviewEnvironmentResponse, 0, len(o.Environments)),
		Folders:      make([]OverviewFolderResponse, 0, len(o.Folders)),
		Keys:         make([]OverviewKeyResponse, 0, len(o.Keys)),
		FolderCount:  o.FolderCount,
		KeyCount:     o.KeyCount,
		PageInfo: httpx.PageInfo{
			NextCursor: httpx.Cursor(o.Next), PrevCursor: httpx.Cursor(o.Prev),
			TotalCount: o.FolderCount + o.KeyCount, Offset: o.Offset,
		},
	}
	for _, e := range o.Environments {
		res.Environments = append(res.Environments, OverviewEnvironmentResponse{Slug: e.Slug, Name: e.Name, Access: e.Access})
	}
	for _, f := range o.Folders {
		res.Folders = append(res.Folders, OverviewFolderResponse{ID: f.ID.String(), Name: f.Name, Description: f.Description, Counts: f.Counts})
	}
	for _, k := range o.Keys {
		res.Keys = append(res.Keys, OverviewKeyResponse{Key: k.Key, Present: k.Present})
	}
	return res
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
	q := secrets.OverviewQuery{Search: query.Get("search"), Environments: query["env"]}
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
	httpx.JSON(w, http.StatusOK, newOverviewResponse(overview))
}
