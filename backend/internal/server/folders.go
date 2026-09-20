package server

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/secrets"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

// FolderResponse is one folder with what it holds.
type FolderResponse struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Path string    `json:"path"`
	// ParentID is null only for an environment's root folder.
	ParentID    *uuid.UUID `json:"parentId"`
	EnvID       uuid.UUID  `json:"envId"`
	Description string     `json:"description"`
	SecretCount int        `json:"secretCount"`
	FolderCount int        `json:"folderCount"`
	CreatedAt   httpx.Time `json:"createdAt"`
	UpdatedAt   httpx.Time `json:"updatedAt"`
}

func newFolderResponse(f store.FolderInfo) FolderResponse {
	return FolderResponse{ID: f.ID, Name: f.Name, Path: f.Path, ParentID: f.ParentID, EnvID: f.EnvironmentID,
		Description: f.Description, SecretCount: f.SecretCount, FolderCount: f.FolderCount,
		CreatedAt: httpx.NewTime(f.CreatedAt), UpdatedAt: httpx.NewTime(f.UpdatedAt)}
}

// FolderListResponse is returned by GET …/folders.
type FolderListResponse struct {
	Folders    []FolderResponse `json:"folders"`
	NextCursor *string          `json:"nextCursor"`
}

type createFolderRequest struct {
	// Path is the folder to create it in; its missing levels are created too.
	Path        string `json:"path"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type patchFolderRequest struct {
	Description *string `json:"description"`
	// Name and ParentPath are rejected until TB-03: a sealed value is still
	// bound to the address it was written at, so nothing can be renamed or
	// moved without opening and re-sealing every version.
	Name       *string `json:"name"`
	ParentPath *string `json:"parentPath"`
}

func (s *Server) listFolders(w http.ResponseWriter, r *http.Request) {
	loc, ok := s.locate(w, r)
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
	c, _ := auth.CallerFrom(r.Context())
	list, next, err := s.secrets.ListFolders(r.Context(), c, loc, path, queryFlag(r, "recursive"), page)
	if s.folderError(w, r, err) {
		return
	}
	res := FolderListResponse{Folders: make([]FolderResponse, 0, len(list)), NextCursor: httpx.Cursor(next)}
	for _, folder := range list {
		res.Folders = append(res.Folders, newFolderResponse(folder))
	}
	httpx.JSON(w, http.StatusOK, res)
}

func (s *Server) createFolder(w http.ResponseWriter, r *http.Request) {
	loc, ok := s.locate(w, r)
	if !ok {
		return
	}
	var req createFolderRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	notePath(r.Context(), req.Path)
	c, _ := auth.CallerFrom(r.Context())
	folder, _, err := s.secrets.CreateFolder(r.Context(), c, loc, req.Path, req.Name, req.Description)
	if s.folderError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusCreated, newFolderResponse(folder))
}

func (s *Server) patchFolder(w http.ResponseWriter, r *http.Request) {
	loc, ok := s.locate(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Fail(w, http.StatusNotFound, secrets.ErrFolderNotFound)
		return
	}
	var req patchFolderRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	// Until TB-03 a folder can only be described. A request that asks for
	// anything else changes nothing at all, rather than half of what it asked
	// for; the field it named travels in params so a client can say which.
	for _, unsupported := range []struct {
		field string
		given *string
	}{{"name", req.Name}, {"parentPath", req.ParentPath}} {
		if unsupported.given != nil {
			httpx.Fail(w, http.StatusBadRequest, errNothingToChange.With(map[string]any{"unsupported": unsupported.field}))
			return
		}
	}
	if req.Description == nil {
		httpx.Fail(w, http.StatusBadRequest, errNothingToChange)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	folder, err := s.secrets.DescribeFolder(r.Context(), c, loc, id, *req.Description)
	if s.folderError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, newFolderResponse(folder))
}

func (s *Server) deleteFolder(w http.ResponseWriter, r *http.Request) {
	loc, ok := s.locate(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Fail(w, http.StatusNotFound, secrets.ErrFolderNotFound)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	if s.folderError(w, r, s.secrets.DeleteFolder(r.Context(), c, loc, id, queryFlag(r, "recursive"))) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// folderError answers the failures every folder route shares and reports
// whether it wrote a response.
func (s *Server) folderError(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, secrets.ErrFolderNotFound):
		httpx.Fail(w, http.StatusNotFound, err)
	case errors.Is(err, secrets.ErrFolderExists):
		httpx.Fail(w, http.StatusConflict, err)
	case errors.Is(err, secrets.ErrFolderNotEmpty):
		httpx.Fail(w, http.StatusConflict, err)
	case errors.Is(err, secrets.ErrForbidden):
		httpx.Fail(w, http.StatusForbidden, err)
	case model.IsKeyError(err), errors.Is(err, model.ErrPathTooLong), errors.Is(err, model.ErrFolderTooDeep),
		errors.Is(err, model.ErrDescriptionTooLong):
		httpx.Fail(w, http.StatusBadRequest, err)
	default:
		s.internalError(w, r, err)
	}
	return true
}
