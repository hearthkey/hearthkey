package server

import (
	"context"
	"net/http"
	"time"

	"github.com/hearthkey/hearthkey-backend/internal/api"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/license"
	"github.com/hearthkey/hearthkey-backend/internal/version"
)

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, api.StatusResponse{
		Name:           "hearthkey",
		Version:        version.Version,
		Commit:         version.Commit,
		Date:           version.Date,
		Uptime:         time.Since(s.started).Truncate(time.Second).String(),
		Database:       s.databaseState(r.Context()),
		UI:             s.uiVersion,
		Mail:           s.mail.Transport(),
		MailConfigured: s.mail.Configured(),
		PublicURL:      s.cfg.PublicURL,
		// Passkeys need an origin to bind to: they are available only where
		// the public URL is HTTPS, or localhost for a developer.
		PasskeysAvailable:  s.passkeysAvailable(),
		WebURL:             s.cfg.WebURL,
		SetupRequired:      s.setupRequired(r),
		SetupTokenRequired: s.auth != nil && s.auth.SetupTokenRequired(),
		DataKeyVersion:     s.dataKeyVersion(),
		// The named feature checks, answered from memory; never a tier.
		Licensed: s.license.Held(),
		Features: api.NewFeaturesResponse(license.FeaturesOf(s.license)),
	})
}

// passkeysAvailable is what the credential service made of the configured
// URLs. A server with no database has no service and answers false, which is
// also what it could do about a passkey.
func (s *Server) passkeysAvailable() bool {
	return s.auth != nil && s.auth.PasskeysAvailable()
}

// setupRequired asks the store; an unreachable database reads as false so
// the status page does not invite setup it cannot perform.
func (s *Server) setupRequired(r *http.Request) bool {
	if s.auth == nil {
		return false
	}
	required, err := s.auth.SetupRequired(r.Context())
	if err != nil {
		s.log.Warn("setup check failed", "err", err)
		return false
	}
	return required
}

// healthz reports process liveness only.
func (s *Server) healthz(w http.ResponseWriter, _ *http.Request) {
	httpx.JSON(w, http.StatusOK, api.HealthResponse{Status: "ok"})
}

// readyz reports whether the server can serve traffic (database reachable).
func (s *Server) readyz(w http.ResponseWriter, r *http.Request) {
	state := s.databaseState(r.Context())
	code := http.StatusOK
	if state != "ok" {
		code = http.StatusServiceUnavailable
	}
	httpx.JSON(w, code, api.HealthResponse{Status: state, Database: state})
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
