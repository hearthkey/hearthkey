package api

import (
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/store"
)

// FolderResponse is one folder with what it holds.
type FolderResponse struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Path string    `json:"path"`
	// ParentID is null only for the project's root folder.
	ParentID    *uuid.UUID `json:"parentId"`
	ProjectID   uuid.UUID  `json:"projectId"`
	Description string     `json:"description"`
	// SecretCount is the secrets directly inside it the caller may describe,
	// across every environment of the project.
	SecretCount int        `json:"secretCount"`
	FolderCount int        `json:"folderCount"`
	CreatedAt   httpx.Time `json:"createdAt"`
	UpdatedAt   httpx.Time `json:"updatedAt"`
}

// NewFolderResponse renders one folder.
func NewFolderResponse(f store.FolderInfo) FolderResponse {
	return FolderResponse{ID: f.ID, Name: f.Name, Path: f.Path, ParentID: f.ParentID, ProjectID: f.ProjectID,
		Description: f.Description, SecretCount: f.SecretCount, FolderCount: f.FolderCount,
		CreatedAt: httpx.NewTime(f.CreatedAt), UpdatedAt: httpx.NewTime(f.UpdatedAt)}
}

// FolderListResponse is returned by GET …/folders.
type FolderListResponse struct {
	Folders []FolderResponse `json:"folders"`
	httpx.PageInfo
}

// FolderRequest is the body of POST …/folders.
type FolderRequest struct {
	// Path is the folder to create it in; its missing levels are created too.
	Path        string `json:"path"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// PatchFolderRequest renames, moves and describes: Name is the new last
// segment, ParentPath the folder it moves into, and either may be given
// alone. A field that is absent is left alone.
type PatchFolderRequest struct {
	Description *string `json:"description"`
	Name        *string `json:"name"`
	ParentPath  *string `json:"parentPath"`
}

// NewFolderListResponse renders one page of folders.
func NewFolderListResponse(list httpx.Listing[store.FolderInfo]) FolderListResponse {
	res := FolderListResponse{Folders: make([]FolderResponse, 0, len(list.Rows)), PageInfo: list.Info()}
	for _, folder := range list.Rows {
		res.Folders = append(res.Folders, NewFolderResponse(folder))
	}
	return res
}
