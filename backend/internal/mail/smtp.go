package mail

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// TLS modes for SMTPConfig.TLS.
const (
	// TLSStartTLS connects in the clear and upgrades with STARTTLS, which
	// the server must offer. The usual choice for port 587.
	TLSStartTLS = "starttls"
	// TLSImplicit opens a TLS connection first. The usual choice for port 465.
	TLSImplicit = "tls"
	// TLSNone never encrypts. Only for a relay on localhost or a private
	// network, such as Mailpit in development; PLAIN authentication is
	// refused over it unless the host is localhost.
	TLSNone = "none"
)

// DefaultSMTPPort is the submission port.
const DefaultSMTPPort = 587

// SMTPConfig is an SMTP relay. Host empty means mail is logged, not sent.
type SMTPConfig struct {
	Host     string
	Port     int
	Username string
	Password string
	// From is the sender address, "Hearthkey <hearthkey@example.com>" or bare.
	From string
	// TLS is one of TLSStartTLS (the default), TLSImplicit or TLSNone.
	TLS string
}

// Validate checks the parts of cfg the environment cannot, once Host is set.
func (c SMTPConfig) Validate() error {
	var errs []error
	if c.Port < 1 || c.Port > 65535 {
		errs = append(errs, fmt.Errorf("smtp port %d is out of range", c.Port))
	}
	if c.From == "" {
		errs = append(errs, errors.New("smtp from address is required"))
	} else if _, err := parseAddress(c.From); err != nil {
		errs = append(errs, fmt.Errorf("smtp from address: %w", err))
	}
	switch c.TLS {
	case TLSStartTLS, TLSImplicit, TLSNone:
	default:
		errs = append(errs, fmt.Errorf("smtp tls mode must be %s, %s or %s", TLSStartTLS, TLSImplicit, TLSNone))
	}
	return errors.Join(errs...)
}

// SMTPSender delivers through one relay, one connection per message.
type SMTPSender struct {
	cfg SMTPConfig
	// tlsConfig is what the client verifies the server against; tests
	// install their own root.
	tlsConfig *tls.Config
	// dialTimeout bounds the whole exchange when ctx has no deadline.
	dialTimeout time.Duration
}

// NewSMTPSender returns a sender for cfg. It does not connect; the first
// Send does, so a relay that is down at start-up does not stop the server.
func NewSMTPSender(cfg SMTPConfig) *SMTPSender {
	return &SMTPSender{
		cfg:         cfg,
		tlsConfig:   &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12},
		dialTimeout: 30 * time.Second,
	}
}

// Transport reports "smtp".
func (s *SMTPSender) Transport() string { return "smtp" }

// Send connects, authenticates when a username is set, and delivers m.
func (s *SMTPSender) Send(ctx context.Context, m Message) error {
	if len(m.To) == 0 {
		return errors.New("mail: no recipients")
	}
	from, err := parseAddress(s.cfg.From)
	if err != nil {
		return fmt.Errorf("mail: from address: %w", err)
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, s.dialTimeout)
		defer cancel()
	}

	addr := net.JoinHostPort(s.cfg.Host, strconv.Itoa(s.cfg.Port))
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("mail: connect to %s: %w", addr, err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	if s.cfg.TLS == TLSImplicit {
		conn = tls.Client(conn, s.tlsConfig)
	}
	c, err := smtp.NewClient(conn, s.cfg.Host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("mail: greeting from %s: %w", addr, err)
	}
	defer func() { _ = c.Close() }()

	if s.cfg.TLS == TLSStartTLS {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return fmt.Errorf("mail: %s does not offer STARTTLS; set HEARTHKEY_SMTP_TLS to %s or %s", addr, TLSImplicit, TLSNone)
		}
		if err := c.StartTLS(s.tlsConfig); err != nil {
			return fmt.Errorf("mail: starttls with %s: %w", addr, err)
		}
	}
	if s.cfg.Username != "" {
		if err := c.Auth(smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, s.cfg.Host)); err != nil {
			return fmt.Errorf("mail: authenticate to %s: %w", addr, err)
		}
	}
	if err := c.Mail(from); err != nil {
		return fmt.Errorf("mail: sender rejected by %s: %w", addr, err)
	}
	for _, to := range m.To {
		rcpt, err := parseAddress(to)
		if err != nil {
			return fmt.Errorf("mail: recipient %q: %w", to, err)
		}
		if err := c.Rcpt(rcpt); err != nil {
			return fmt.Errorf("mail: recipient %s rejected by %s: %w", rcpt, addr, err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("mail: data to %s: %w", addr, err)
	}
	if _, err := w.Write(m.encode(s.cfg.From, s.cfg.Host)); err != nil {
		return fmt.Errorf("mail: write to %s: %w", addr, err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("mail: %s did not accept the message: %w", addr, err)
	}
	return c.Quit()
}

// parseAddress accepts "Name <user@host>" or "user@host" and returns the
// bare address for the envelope.
func parseAddress(s string) (string, error) {
	if start := strings.LastIndexByte(s, '<'); start >= 0 && strings.HasSuffix(s, ">") {
		s = s[start+1 : len(s)-1]
	}
	s = strings.TrimSpace(s)
	at := strings.IndexByte(s, '@')
	if at <= 0 || at == len(s)-1 || strings.ContainsAny(s, " \t\r\n<>,") {
		return "", fmt.Errorf("%q is not an email address", s)
	}
	return s, nil
}

// encode renders the message as RFC 5322 text: UTF-8 subject, plain-text
// body in quoted-printable so long lines and non-ASCII survive any relay.
func (m Message) encode(from, host string) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\n", from)
	fmt.Fprintf(&b, "To: %s\r\n", strings.Join(m.To, ", "))
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", m.Subject))
	fmt.Fprintf(&b, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	fmt.Fprintf(&b, "Message-ID: <%s@%s>\r\n", uuid.NewString(), host)
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=utf-8\r\n")
	b.WriteString("Content-Transfer-Encoding: quoted-printable\r\n")
	b.WriteString("\r\n")
	qp := quotedprintable.NewWriter(&b)
	_, _ = qp.Write([]byte(strings.ReplaceAll(m.Text, "\r\n", "\n")))
	_ = qp.Close()
	return b.Bytes()
}
