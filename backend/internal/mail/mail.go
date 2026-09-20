// Package mail is the seam outbound mail goes through. The server picks a
// Sender at start from HEARTHKEY_SMTP_*: with no host set, messages are
// written to the log; with a host set, they go out over SMTP. A service or
// handler never calls a Sender directly: Mailer (mailer.go) is the one
// type they call, rendering one of the typed Templates (templates.go) and
// addressing it with a link from Links (links.go), never from a request.
// `hearthkey-server -send-test-mail` exercises the transport for operators
// the same way any other caller would.
package mail

import (
	"context"
	"log/slog"
)

// Message is a plain-text message. The sender fills in From.
type Message struct {
	To      []string
	Subject string
	Text    string
}

// Sender delivers messages.
type Sender interface {
	// Send delivers m or returns why it could not.
	Send(ctx context.Context, m Message) error
	// Transport names the delivery path, "log" or "smtp", for the start-up
	// log and the status endpoint.
	Transport() string
}

// NewSender chooses the sender for cfg: SMTP when a host is set, else the log.
func NewSender(cfg SMTPConfig, log *slog.Logger) Sender {
	if cfg.Host == "" {
		return NewLogSender(log)
	}
	return NewSMTPSender(cfg)
}

// LogSender writes each message to the log instead of sending it. It is the
// default, so a fresh install without an SMTP relay still shows an operator
// what would have gone out, including the body: in development that is how
// a reset link is found.
type LogSender struct {
	log *slog.Logger
}

// NewLogSender returns a sender that logs at info level.
func NewLogSender(log *slog.Logger) *LogSender {
	return &LogSender{log: log}
}

// Send logs the message and reports success.
func (s *LogSender) Send(ctx context.Context, m Message) error {
	s.log.InfoContext(ctx, "mail not sent: no SMTP host configured", "to", m.To, "subject", m.Subject, "text", m.Text)
	return nil
}

// Transport reports "log".
func (s *LogSender) Transport() string { return "log" }
