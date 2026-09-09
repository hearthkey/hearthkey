package server

import (
	"context"
	"net/http"
	"time"

	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/version"
)

// StatusResponse is returned by GET /api/v1/status.
type StatusResponse struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	Commit   string `json:"commit"`
	Date     string `json:"date"`
	Uptime   string `json:"uptime"`
	Database string `json:"database"`
	UI       string `json:"ui"`
	// DataKeyVersion is the active data key. A restore onto the wrong root
	// key never gets this far, but a client can use it to tell installs apart.
	DataKeyVersion int `json:"dataKeyVersion"`
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, StatusResponse{
		Name:           "hearthkey",
		Version:        version.Version,
		Commit:         version.Commit,
		Date:           version.Date,
		Uptime:         time.Since(s.started).Truncate(time.Second).String(),
		Database:       s.databaseState(r.Context()),
		UI:             s.uiVersion,
		DataKeyVersion: s.dataKeyVersion(),
	})
}

// healthz reports process liveness only.
func (s *Server) healthz(w http.ResponseWriter, _ *http.Request) {
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// readyz reports whether the server can serve traffic (database reachable).
func (s *Server) readyz(w http.ResponseWriter, r *http.Request) {
	state := s.databaseState(r.Context())
	code := http.StatusOK
	if state != "ok" {
		code = http.StatusServiceUnavailable
	}
	httpx.JSON(w, code, map[string]string{"status": state, "database": state})
}

func (s *Server) databaseState(ctx context.Context) string {
	if s.pool == nil {
		return "unavailable"
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := s.pool.Ping(ctx); err != nil {
		s.log.Warn("database ping failed", "err", err)
		return "unavailable"
	}
	return "ok"
}

func (s *Server) dataKeyVersion() int {
	if s.ring == nil {
		return 0
	}
	return s.ring.ActiveVersion()
}
