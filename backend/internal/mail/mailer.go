package mail

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/audit"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// sendTimeout bounds a Send or SendDetached call when its context carries
// no shorter deadline of its own.
const sendTimeout = 10 * time.Second

// Mail attempt outcomes: the fixed enumeration the "outcome" metric label
// and the audit trail use.
const (
	outcomeSent          = "sent"
	outcomeFailed        = "failed"
	outcomeNotConfigured = "not_configured"
)

// Recipient is who a message is addressed to. UserID is optional (the
// zero uuid.UUID) for a caller with nobody to name, such as an operator's
// ad hoc -send-test-mail address; when set, it is what mail.sent and
// mail.failed carry to the audit log. The address itself never reaches
// the audit log or, on a failure, the error log.
type Recipient struct {
	Address string
	UserID  uuid.UUID
}

// MetricsRecorder counts one mail.Mailer attempt by template and outcome
// (sent, failed, not_configured — both fixed enumerations).
// internal/metrics implements it. A Mailer with none attached records
// nothing.
type MetricsRecorder interface {
	RecordMailAttempt(template, outcome string)
}

// Mailer is the only type a service or handler may call to send mail;
// nothing else may call Sender.Send or net/smtp directly. Send and
// SendDetached never return an error to their caller: a failed send is
// logged without the body or the link, counted, and audited, and the
// request that caused it carries on regardless, because the fallback (the
// link shown once, or the change already made) does not depend on mail
// having worked.
//
// There is no queue and no retry here: a send happens once, inside the
// request or just after it. Retrying belongs to the background job that
// does not exist yet (D19); until then a caller that gets back false
// still has the link it already built to show or send again by hand.
type Mailer struct {
	sender  Sender
	audit   audit.Sink
	metrics MetricsRecorder
	log     *slog.Logger
	wg      sync.WaitGroup
}

// NewMailer returns a Mailer sending through sender and auditing through
// sink. A nil sink logs events instead, the same default server.New uses
// elsewhere.
func NewMailer(sender Sender, sink audit.Sink, log *slog.Logger) *Mailer {
	if sink == nil {
		sink = audit.NewLogSink(log)
	}
	return &Mailer{sender: sender, audit: sink, log: log}
}

// SetMetrics attaches the counter recorder. It is called once at start-up,
// before the server accepts any request: metrics.New needs the database
// pool, which is not open yet when the Mailer itself must exist (for
// -send-test-mail's sake), so the recorder cannot be a constructor
// argument.
func (m *Mailer) SetMetrics(r MetricsRecorder) { m.metrics = r }

// Configured is true only for the SMTP transport: it is what GET /status
// reports as mailConfigured.
func (m *Mailer) Configured() bool { return m.sender.Transport() == "smtp" }

// Transport is the underlying Sender's, "smtp" or "log", for GET /status.
func (m *Mailer) Transport() string { return m.sender.Transport() }

// Send renders tmpl and sends it to to.Address, within ten seconds unless
// ctx already carries a shorter deadline. It reports whether a message
// really left through SMTP: false on the log transport, and false on any
// failure — never an error.
func (m *Mailer) Send(ctx context.Context, to Recipient, tmpl Template) bool {
	return m.send(ctx, to, tmpl)
}

// SendDetached does the same on its own goroutine with a background
// context, for a caller whose response time must not depend on whether
// anything was sent (POST /auth/password/forgot). Shutdown waits for
// every outstanding call before the process exits.
func (m *Mailer) SendDetached(to Recipient, tmpl Template) {
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		m.send(context.Background(), to, tmpl)
	}()
}

// Shutdown waits for outstanding SendDetached calls, up to ctx's deadline.
func (m *Mailer) Shutdown(ctx context.Context) {
	done := make(chan struct{})
	go func() {
		m.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

func (m *Mailer) send(ctx context.Context, to Recipient, tmpl Template) bool {
	name := tmpl.Name()
	msg := tmpl.Render()
	msg.To = []string{to.Address}

	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, sendTimeout)
		defer cancel()
	}

	if !m.Configured() {
		m.record(name, outcomeNotConfigured)
		return false
	}

	if err := m.sender.Send(ctx, msg); err != nil {
		// Enough to see that sending is broken and which template was
		// affected: never the rendered body, and so never a link or a
		// token either.
		m.log.ErrorContext(ctx, "mail send failed", "template", name, "err", err)
		m.audit.Record(ctx, audit.Event{Action: audit.MailFailed, Template: name, Target: recipientPrincipal(to), At: time.Now()})
		m.record(name, outcomeFailed)
		return false
	}
	m.audit.Record(ctx, audit.Event{Action: audit.MailSent, Template: name, Target: recipientPrincipal(to), At: time.Now()})
	m.record(name, outcomeSent)
	return true
}

// recipientPrincipal is nil when the caller named no user, so the audit
// event carries no target rather than a fabricated one.
func recipientPrincipal(to Recipient) *model.Principal {
	if to.UserID == uuid.Nil {
		return nil
	}
	return &model.Principal{Type: model.PrincipalUser, ID: to.UserID}
}

func (m *Mailer) record(template, outcome string) {
	if m.metrics != nil {
		m.metrics.RecordMailAttempt(template, outcome)
	}
}
