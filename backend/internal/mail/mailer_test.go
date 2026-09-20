package mail

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/audit"
)

// fakeSender is a Sender whose behaviour and observations are set by the
// test, for exercising Mailer without a real network.
type fakeSender struct {
	transport string
	err       error

	mu     sync.Mutex
	gotCtx context.Context
	gotMsg Message
}

func (f *fakeSender) Send(ctx context.Context, m Message) error {
	f.mu.Lock()
	f.gotCtx, f.gotMsg = ctx, m
	f.mu.Unlock()
	return f.err
}

func (f *fakeSender) Transport() string { return f.transport }

// fakeRecorder captures every RecordMailAttempt call.
type fakeRecorder struct {
	mu    sync.Mutex
	calls [][2]string
}

func (f *fakeRecorder) RecordMailAttempt(template, outcome string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, [2]string{template, outcome})
}

func discardLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestMailerNotConfiguredRecordsNoAuditAndFalse(t *testing.T) {
	sink := &audit.Memory{}
	rec := &fakeRecorder{}
	sender := &fakeSender{transport: "log"}
	m := NewMailer(sender, sink, discardLogger())
	m.SetMetrics(rec)

	sent := m.Send(context.Background(), Recipient{Address: "a@example.com"}, TestParams{Version: "1.0"})
	if sent {
		t.Fatal("log transport reported sent")
	}
	if m.Configured() {
		t.Fatal("log transport reported configured")
	}
	if len(sink.Events) != 0 {
		t.Fatalf("a non-attempt was audited: %+v", sink.Events)
	}
	if len(rec.calls) != 1 || rec.calls[0] != [2]string{"test", "not_configured"} {
		t.Fatalf("metric calls: %+v", rec.calls)
	}
}

func TestMailerSentRecordsAuditAndMetric(t *testing.T) {
	sink := &audit.Memory{}
	rec := &fakeRecorder{}
	sender := &fakeSender{transport: "smtp"}
	m := NewMailer(sender, sink, discardLogger())
	m.SetMetrics(rec)
	id := uuid.New()

	sent := m.Send(context.Background(), Recipient{Address: "dana@example.com", UserID: id}, TestParams{Version: "1.0"})
	if !sent {
		t.Fatal("smtp transport reported not sent")
	}
	if !m.Configured() {
		t.Fatal("smtp transport reported not configured")
	}
	if len(sink.Events) != 1 {
		t.Fatalf("audit events: %+v", sink.Events)
	}
	e := sink.Events[0]
	if e.Action != audit.MailSent || e.Template != "test" || e.Target == nil || e.Target.ID != id {
		t.Fatalf("audit event: %+v", e)
	}
	if len(rec.calls) != 1 || rec.calls[0] != [2]string{"test", "sent"} {
		t.Fatalf("metric calls: %+v", rec.calls)
	}
	if len(sender.gotMsg.To) != 1 || sender.gotMsg.To[0] != "dana@example.com" {
		t.Fatalf("to: %v", sender.gotMsg.To)
	}
	if _, ok := sender.gotCtx.Deadline(); !ok {
		t.Fatal("no default deadline installed")
	}
}

func TestMailerWithNoRecipientIDAuditsNoTarget(t *testing.T) {
	sink := &audit.Memory{}
	m := NewMailer(&fakeSender{transport: "smtp"}, sink, discardLogger())
	m.Send(context.Background(), Recipient{Address: "a@example.com"}, TestParams{Version: "1.0"})
	if len(sink.Events) != 1 || sink.Events[0].Target != nil {
		t.Fatalf("audit event: %+v", sink.Events)
	}
}

func TestMailerFailureAuditsAndDoesNotLeak(t *testing.T) {
	var logbuf bytes.Buffer
	sink := &audit.Memory{}
	rec := &fakeRecorder{}
	sender := &fakeSender{transport: "smtp", err: errors.New("mail: recipient rejected by relay: 550 no such mailbox")}
	m := NewMailer(sender, sink, slog.New(slog.NewTextHandler(&logbuf, nil)))
	m.SetMetrics(rec)

	link := "https://hearthkey.example/reset-password/hkr_verysecrettoken"
	sent := m.Send(context.Background(), Recipient{Address: "a@example.com"}, PasswordResetParams{Link: link, ExpiresAt: time.Now().Add(time.Hour)})
	if sent {
		t.Fatal("failure reported sent")
	}
	if len(sink.Events) != 1 || sink.Events[0].Action != audit.MailFailed || sink.Events[0].Template != "password_reset" {
		t.Fatalf("audit event: %+v", sink.Events)
	}
	if len(rec.calls) != 1 || rec.calls[0] != [2]string{"password_reset", "failed"} {
		t.Fatalf("metric calls: %+v", rec.calls)
	}
	if got := logbuf.String(); strings.Contains(got, link) || strings.Contains(got, "verysecrettoken") {
		t.Fatalf("log line leaked the link: %s", got)
	}
}

func TestMailerKeepsCallersShorterDeadline(t *testing.T) {
	sender := &fakeSender{transport: "smtp"}
	m := NewMailer(sender, nil, discardLogger())
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	m.Send(ctx, Recipient{Address: "a@example.com"}, TestParams{Version: "x"})
	deadline, ok := sender.gotCtx.Deadline()
	if !ok || time.Until(deadline) > 5*time.Second {
		t.Fatalf("caller's shorter deadline was overridden: %v", deadline)
	}
}

// blockingSender never returns from Send until release is closed or ctx
// ends, for testing that Shutdown waits for a detached send.
type blockingSender struct {
	transport string
	release   chan struct{}
}

func (b *blockingSender) Send(ctx context.Context, _ Message) error {
	select {
	case <-b.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (b *blockingSender) Transport() string { return b.transport }

func TestMailerSendDetachedWaitsOnShutdown(t *testing.T) {
	release := make(chan struct{})
	sender := &blockingSender{transport: "smtp", release: release}
	m := NewMailer(sender, nil, discardLogger())

	m.SendDetached(Recipient{Address: "a@example.com"}, TestParams{Version: "x"})
	time.Sleep(20 * time.Millisecond) // let the goroutine start and block inside Send

	done := make(chan struct{})
	go func() {
		m.Shutdown(context.Background())
		close(done)
	}()
	select {
	case <-done:
		t.Fatal("Shutdown returned before the detached send finished")
	case <-time.After(50 * time.Millisecond):
	}

	close(release)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Shutdown did not return once the detached send finished")
	}
}

func TestMailerShutdownRespectsItsOwnDeadline(t *testing.T) {
	sender := &blockingSender{transport: "smtp", release: make(chan struct{})} // never released
	m := NewMailer(sender, nil, discardLogger())
	m.SendDetached(Recipient{Address: "a@example.com"}, TestParams{Version: "x"})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	start := time.Now()
	m.Shutdown(ctx)
	if time.Since(start) > time.Second {
		t.Fatalf("Shutdown ignored its context deadline: took %v", time.Since(start))
	}
}

// fakeSMTPRelay speaks just enough SMTP to accept or reject one message,
// so Mailer's SMTP path is exercised without a real network relay (the
// acceptance criterion's Mailpit check, substituted the same way the
// database-backed tests substitute their own database).
func fakeSMTPRelay(t *testing.T, reject bool) (addr string, delivered <-chan string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	deliveries := make(chan string, 1)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				rw := bufio.NewReadWriter(bufio.NewReader(c), bufio.NewWriter(c))
				reply := func(s string) { _, _ = rw.WriteString(s + "\r\n"); _ = rw.Flush() }
				reply("220 fake ESMTP")
				var body strings.Builder
				inData := false
				for {
					line, err := rw.ReadString('\n')
					if err != nil {
						return
					}
					if inData {
						if line == ".\r\n" {
							inData = false
							reply("250 queued")
							deliveries <- body.String()
							continue
						}
						body.WriteString(line)
						continue
					}
					verb, _, _ := strings.Cut(strings.TrimRight(line, "\r\n"), " ")
					switch strings.ToUpper(verb) {
					case "EHLO":
						reply("250 fake")
					case "MAIL":
						if reject {
							reply("550 mailbox unavailable")
						} else {
							reply("250 ok")
						}
					case "RCPT":
						reply("250 ok")
					case "DATA":
						inData = true
						reply("354 go")
					case "QUIT":
						reply("221 bye")
						return
					default:
						reply("500 what")
					}
				}
			}(conn)
		}
	}()
	return ln.Addr().String(), deliveries
}

func smtpSenderFor(t *testing.T, addr string) *SMTPSender {
	t.Helper()
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}
	return NewSMTPSender(SMTPConfig{Host: host, Port: port, From: "Hearthkey <hearthkey@example.com>", TLS: TLSNone})
}

// TestMailerOverSMTPDeliversEveryTemplate stands in for the acceptance
// criterion's "every template arrives in Mailpit, and each link starts
// with the public URL": a fake relay in place of Mailpit, for the same
// reason the database-backed tests use their own database rather than a
// shared one. Every template this task defines is sent over a real SMTP
// exchange, and the three that carry a link are checked to start with the
// configured public URL in what the relay actually received.
func TestMailerOverSMTPDeliversEveryTemplate(t *testing.T) {
	links := NewLinks("https://hearthkey.example")
	const publicURL = "https://hearthkey.example"
	expiry := time.Now().Add(72 * time.Hour)

	for _, tc := range []struct {
		tmpl     Template
		wantLink string // "" for a notice
	}{
		{InvitationParams{InviterName: "Erik", Link: links.Invitation("hki_abc"), ExpiresAt: expiry}, links.Invitation("hki_abc")},
		{PasswordResetParams{Link: links.PasswordReset("hkr_abc"), ExpiresAt: expiry}, links.PasswordReset("hkr_abc")},
		{EmailConfirmParams{Link: links.EmailConfirm("hke_abc"), ExpiresAt: expiry}, links.EmailConfirm("hke_abc")},
		{PasswordChangedParams{}, ""},
		{EmailChangeRequestedParams{NewEmail: "new@example.com"}, ""},
		{EmailChangedParams{NewEmail: "new@example.com"}, ""},
		{MFAResetParams{}, ""},
		{TestParams{Version: "1.0"}, ""},
	} {
		t.Run(tc.tmpl.Name(), func(t *testing.T) {
			addr, delivered := fakeSMTPRelay(t, false)
			m := NewMailer(smtpSenderFor(t, addr), &audit.Memory{}, discardLogger())

			sent := m.Send(context.Background(), Recipient{Address: "dana@example.com"}, tc.tmpl)
			if !sent {
				t.Fatal("send over the fake relay failed")
			}
			body := <-delivered
			if tc.wantLink != "" && !strings.Contains(body, tc.wantLink) {
				t.Fatalf("delivered message missing the link:\n%s", body)
			}
			if tc.wantLink != "" && !strings.Contains(tc.wantLink, publicURL) {
				t.Fatalf("test bug: %q does not start with %q", tc.wantLink, publicURL)
			}
		})
	}
}

// TestMailerOverSMTPRejectedRecordsFailure is the acceptance criterion
// "against a relay that rejects the message, Send returns false within
// the bound, records mail.failed, and the log line contains neither the
// body nor a token", against a real (fake) SMTP exchange rather than a
// stubbed Sender.
func TestMailerOverSMTPRejectedRecordsFailure(t *testing.T) {
	addr, _ := fakeSMTPRelay(t, true)
	sink := &audit.Memory{}
	var logbuf bytes.Buffer
	m := NewMailer(smtpSenderFor(t, addr), sink, slog.New(slog.NewTextHandler(&logbuf, nil)))

	link := "https://hearthkey.example/reset-password/hkr_verysecrettoken"
	start := time.Now()
	sent := m.Send(context.Background(), Recipient{Address: "dana@example.com"},
		PasswordResetParams{Link: link, ExpiresAt: time.Now().Add(time.Hour)})
	if elapsed := time.Since(start); elapsed > sendTimeout {
		t.Fatalf("Send exceeded its bound: %v", elapsed)
	}
	if sent {
		t.Fatal("rejected message reported sent")
	}
	if len(sink.Events) != 1 || sink.Events[0].Action != audit.MailFailed {
		t.Fatalf("audit events: %+v", sink.Events)
	}
	if got := logbuf.String(); strings.Contains(got, "verysecrettoken") || strings.Contains(got, link) {
		t.Fatalf("log line leaked the link: %s", got)
	}
}
