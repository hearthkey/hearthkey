package api

import (
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// CLILoginStartResponse is returned by POST /auth/cli. The CLI keeps the
// secret, puts the id in the link it shows and prints the user code beside
// it for the person to type into the approval page.
type CLILoginStartResponse struct {
	ID           string     `json:"id"`
	Secret       string     `json:"secret"`
	UserCode     string     `json:"userCode"`
	ExpiresAt    httpx.Time `json:"expiresAt"`
	PollInterval int        `json:"pollInterval"`
}

// CLILoginResponse describes a pending login to the web UI. Label is what
// the starter said about itself; StartedFrom and ViewedFrom are the
// addresses the server saw the start and this request come from, so the
// page can show where the request came from and whether that is where the
// approver is.
type CLILoginResponse struct {
	ID          string               `json:"id"`
	Label       string               `json:"label"`
	StartedFrom string               `json:"startedFrom"`
	ViewedFrom  string               `json:"viewedFrom"`
	Status      model.CLILoginStatus `json:"status"`
	CreatedAt   httpx.Time           `json:"createdAt"`
	ExpiresAt   httpx.Time           `json:"expiresAt"`
}

// CLILoginPollResponse is returned by POST /auth/cli/{id}/poll. Token,
// ExpiresAt and User are present only when Status is approved.
type CLILoginPollResponse struct {
	Status    string        `json:"status"`
	Token     string        `json:"token,omitempty"`
	ExpiresAt *httpx.Time   `json:"expiresAt,omitempty"`
	User      *UserResponse `json:"user,omitempty"`
}

// StartCLILoginRequest is the optional body of POST /auth/cli.
type StartCLILoginRequest struct {
	Label string `json:"label"`
}

// ApproveCLILoginRequest is the body of POST /auth/cli/{id}/approve: the
// code the CLI printed, typed by the person approving.
type ApproveCLILoginRequest struct {
	UserCode string `json:"userCode"`
}

// PollCLILoginRequest is the body of POST /auth/cli/{id}/poll: the secret
// only the CLI that started the login holds.
type PollCLILoginRequest struct {
	Secret string `json:"secret"`
}

// NewCLILoginStartResponse renders a login the CLI has just started.
func NewCLILoginStartResponse(start auth.CLILoginStart) CLILoginStartResponse {
	return CLILoginStartResponse{
		ID: start.ID.String(), Secret: start.Secret, UserCode: start.UserCode,
		ExpiresAt: httpx.NewTime(start.ExpiresAt), PollInterval: start.PollInterval,
	}
}

// NewCLILoginResponse renders a pending login for the approval page;
// viewedFrom is the address the page's own request came from.
func NewCLILoginResponse(row model.CLILogin, viewedFrom string) CLILoginResponse {
	return CLILoginResponse{
		ID: row.ID.String(), Label: row.Label, StartedFrom: row.StartedFrom, ViewedFrom: viewedFrom, Status: row.Status,
		CreatedAt: httpx.NewTime(row.CreatedAt), ExpiresAt: httpx.NewTime(row.ExpiresAt),
	}
}

// NewCLILoginPollResponse renders one poll: the status alone, and the
// session with the user it belongs to once the login is approved.
func NewCLILoginPollResponse(res auth.CLILoginPoll) CLILoginPollResponse {
	if res.Status != string(model.CLILoginApproved) {
		return CLILoginPollResponse{Status: res.Status}
	}
	exp := httpx.NewTime(res.Session.ExpiresAt)
	user := NewUserResponse(res.User)
	return CLILoginPollResponse{Status: res.Status, Token: res.Session.Token, ExpiresAt: &exp, User: &user}
}
