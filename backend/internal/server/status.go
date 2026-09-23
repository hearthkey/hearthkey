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
	// Mail is how outbound mail leaves: "smtp", or "log" when no relay is
	// configured and messages only reach the server log.
	Mail string `json:"mail"`
	// MailConfigured is true only for the SMTP transport.
	MailConfigured bool `json:"mailConfigured"`
	// PublicURL is HEARTHKEY_PUBLIC_URL, or "" when unset: where a mailed
	// or displayed link points.
	PublicURL string `json:"publicUrl"`
	// PasskeysAvailable says whether this server can register and verify
	// passkeys. It is false without a public URL that is HTTPS or localhost,
	// and the login page then offers the password only.
	PasskeysAvailable bool `json:"passkeysAvailable"`
	// WebURL is where the web UI is served when it is not this process;
	// empty means the same origin as the API. Clients build browser links from it.
	WebURL string `json:"webUrl,omitempty"`
	// SetupRequired is true until the admin user has been created; the UI
	// and CLI send first-run callers to setup instead of login.
	SetupRequired bool `json:"setupRequired"`
	// SetupTokenRequired says that setup also asks for the token this server
	// derived from its root key, so a client asks for it rather than
	// collecting a password the server will refuse. It says nothing about
	// what the token is.
	SetupTokenRequired bool `json:"setupTokenRequired"`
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
