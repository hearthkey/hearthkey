package api

import (
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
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

// NewSecretResponse renders a secret without its value; hidden says the
// caller may describe it and not read it.
func NewSecretResponse(s store.SecretInfo, hidden bool) SecretResponse {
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

// NewPutSecretResponse renders a write: the secret, the warn-level findings
// and the folders it created.
func NewPutSecretResponse(res secrets.PutResult, hidden bool) PutSecretResponse {
	created := make([]string, 0, len(res.CreatedFolders))
	for _, folder := range res.CreatedFolders {
		created = append(created, folder.Path)
	}
	return PutSecretResponse{SecretResponse: NewSecretResponse(res.Secret, hidden), Warnings: NewErrorBodies(res.Warnings), CreatedFolders: created}
}

// NewErrorBodies renders warn-level findings the way an error body is
// rendered, so a client words them from the same code table.
func NewErrorBodies(warnings []*apierr.Error) []httpx.ErrorBody {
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

// NewSecretValueResponse renders a secret with the value of one version, or
// with none when the caller may not read it.
func NewSecretValueResponse(v secrets.Value) SecretValueResponse {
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

// ExportSecretsRequest selects the folders to export: their secrets, and
// those of everything below them when recursive. No paths means every secret
// the caller may read in the environment. It pages on the query string, like
// every other listing, never in the body.
type ExportSecretsRequest struct {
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

// ExportSecretsResponse is returned by POST …/secrets:export.
type ExportSecretsResponse struct {
	Secrets []ExportSecretResponse `json:"secrets"`
	httpx.PageInfo
}

// MoveSecretsRequest names the keys to move and the two folders. Both must
// exist: a move creates neither.
type MoveSecretsRequest struct {
	From string   `json:"from"`
	To   string   `json:"to"`
	Keys []string `json:"keys"`
}

// MoveSecretsResponse is returned by POST …/secrets:move.
type MoveSecretsResponse struct {
	Moved int `json:"moved"`
}

// PutSecretRequest is the body of PUT …/secrets/*.
type PutSecretRequest struct {
	Value   *string `json:"value"`
	Comment *string `json:"comment"`
	// AcknowledgeWarnings accepts the warn-level key checks a previous
	// attempt answered with key_acknowledgement_required.
	AcknowledgeWarnings bool `json:"acknowledgeWarnings"`
	// CreateFolders asks for the missing levels of the address to be
	// created with the write. False by default.
	CreateFolders bool `json:"createFolders"`
	// Add says the write means to add the key. If it is already there, the
	// project's secretOverwrite answers: secret_exists, a secret_exists
	// warning to acknowledge, or an ordinary update. False by default, which
	// is an upsert.
	Add bool `json:"add"`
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

// NewOverviewResponse renders one page of the overview grid. Its page fields
// are the overview's own, since it pages two kinds of row as one listing.
func NewOverviewResponse(o secrets.Overview) OverviewResponse {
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

// NewSecretListResponse renders one page of secrets. hidden answers, for each,
// whether the caller may describe it and not read its value.
func NewSecretListResponse(list httpx.Listing[store.SecretInfo], hidden func(store.SecretInfo) bool) SecretListResponse {
	res := SecretListResponse{Secrets: make([]SecretResponse, 0, len(list.Rows)), PageInfo: list.Info()}
	for _, sec := range list.Rows {
		res.Secrets = append(res.Secrets, NewSecretResponse(sec, hidden(sec)))
	}
	return res
}

// NewSecretVersionsResponse renders a secret's history, with no value.
func NewSecretVersionsResponse(sec store.SecretInfo, versions []store.SecretVersionInfo) SecretVersionsResponse {
	res := SecretVersionsResponse{
		Key: sec.Key, Path: sec.Path, CurrentVersion: sec.CurrentVersion,
		Versions: make([]SecretVersionResponse, 0, len(versions)),
	}
	for _, v := range versions {
		res.Versions = append(res.Versions, SecretVersionResponse{
			Version: v.Version, CreatedBy: v.CreatedBy, CreatedByName: v.CreatedByName, CreatedAt: httpx.NewTime(v.CreatedAt),
		})
	}
	return res
}

// NewExportSecretsResponse renders one page of an export.
func NewExportSecretsResponse(values httpx.Listing[secrets.Value]) ExportSecretsResponse {
	res := ExportSecretsResponse{Secrets: make([]ExportSecretResponse, 0, len(values.Rows)), PageInfo: values.Info()}
	for _, v := range values.Rows {
		res.Secrets = append(res.Secrets, ExportSecretResponse{Key: v.Secret.Key, Path: v.Secret.Path, Value: v.Value, Version: v.Version.Version})
	}
	return res
}
