package api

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
	// Features is what the operator turned on, one boolean per feature, which
	// is what a client decides what to offer from.
	Features FeaturesResponse `json:"features"`
}

// FeaturesResponse is every optional feature, answered by name.
type FeaturesResponse struct {
	// Organizations is HEARTHKEY_ORGANIZATIONS. Off, organizations that exist
	// are still read, enforced and can be emptied and removed; nothing grows.
	Organizations bool `json:"organizations"`
}

// HealthResponse is returned by GET /healthz, which sets Status alone, and GET
// /readyz, which sets both. Database comes first so that the two fields are
// written in the order they always have been.
type HealthResponse struct {
	Database string `json:"database,omitempty"`
	Status   string `json:"status"`
}
