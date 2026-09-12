package mail

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"log/slog"
	"math/big"
	"mime/quotedprintable"
	"net"
	"strings"
	"testing"
	"time"
)

// delivery is what the fake relay saw.
type delivery struct {
	from string
	to   []string
	data string
	tls  bool
	auth string
}

// fakeRelay speaks just enough SMTP for one message per connection. With
// cert set it offers STARTTLS and upgrades; without it, it does not.
func fakeRelay(t *testing.T, cert *tls.Certificate) (addr string, got <-chan delivery) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	ch := make(chan delivery, 4)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go serveOne(conn, cert, ch)
		}
	}()
	return ln.Addr().String(), ch
}

func serveOne(conn net.Conn, cert *tls.Certificate, ch chan<- delivery) {
	defer func() { _ = conn.Close() }()
	var d delivery
	rw := bufio.NewReadWriter(bufio.NewReader(conn), bufio.NewWriter(conn))
	reply := func(s string) { _, _ = rw.WriteString(s + "\r\n"); _ = rw.Flush() }
	reply("220 fake ESMTP")
	for {
		line, err := rw.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		verb, arg, _ := strings.Cut(line, " ")
		switch strings.ToUpper(verb) {
		case "EHLO":
			if cert != nil && !d.tls {
				reply("250-fake")
				reply("250-STARTTLS")
			} else {
				reply("250-fake")
			}
			reply("250 AUTH PLAIN")
		case "STARTTLS":
			reply("220 go ahead")
			tconn := tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{*cert}, MinVersion: tls.VersionTLS12})
			if err := tconn.Handshake(); err != nil {
				return
			}
			conn = tconn
			rw = bufio.NewReadWriter(bufio.NewReader(conn), bufio.NewWriter(conn))
			d.tls = true
		case "AUTH":
			d.auth = arg
			reply("235 ok")
		case "MAIL":
			d.from = strings.TrimSuffix(strings.TrimPrefix(arg, "FROM:<"), ">")
			reply("250 ok")
		case "RCPT":
			d.to = append(d.to, strings.TrimSuffix(strings.TrimPrefix(arg, "TO:<"), ">"))
			reply("250 ok")
		case "DATA":
			reply("354 go")
			var body strings.Builder
			for {
				l, err := rw.ReadString('\n')
				if err != nil || l == ".\r\n" {
					break
				}
				body.WriteString(l)
			}
			d.data = body.String()
			reply("250 queued")
			ch <- d
		case "QUIT":
			reply("221 bye")
			return
		default:
			reply("500 what")
		}
	}
}

func selfSigned(t *testing.T) (*tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "127.0.0.1"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	return &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}, pool
}

func sender(t *testing.T, addr, mode string, roots *x509.CertPool) *SMTPSender {
	t.Helper()
	host, port, _ := net.SplitHostPort(addr)
	var p int
	for _, c := range port {
		p = p*10 + int(c-'0')
	}
	s := NewSMTPSender(SMTPConfig{Host: host, Port: p, From: "Hearthkey <hearthkey@example.com>", TLS: mode})
	if roots != nil {
		s.tlsConfig.RootCAs = roots
	}
	return s
}

func TestSMTPSenderPlain(t *testing.T) {
	addr, got := fakeRelay(t, nil)
	s := sender(t, addr, TLSNone, nil)
	msg := Message{To: []string{"admin@example.com", "Ops <ops@example.com>"}, Subject: "Hearthkey: test ✓", Text: "Line one\nlong " + strings.Repeat("x", 100) + " ünïcode\n"}
	if err := s.Send(context.Background(), msg); err != nil {
		t.Fatal(err)
	}
	d := <-got
	if d.from != "hearthkey@example.com" || strings.Join(d.to, ",") != "admin@example.com,ops@example.com" || d.tls || d.auth != "" {
		t.Fatalf("envelope %+v", d)
	}
	headers, body, _ := strings.Cut(d.data, "\r\n\r\n")
	for _, want := range []string{"From: Hearthkey <hearthkey@example.com>", "To: admin@example.com, Ops <ops@example.com>", "Subject: =?utf-8?q?Hearthkey:_test_=E2=9C=93?=", "Content-Type: text/plain; charset=utf-8", "Message-ID: <"} {
		if !strings.Contains(headers, want) {
			t.Errorf("header %q missing in\n%s", want, headers)
		}
	}
	decoded, err := new(bytes.Buffer), error(nil)
	_, err = decoded.ReadFrom(quotedprintable.NewReader(strings.NewReader(body)))
	if err != nil || decoded.String() != strings.ReplaceAll(msg.Text, "\n", "\r\n") {
		t.Fatalf("body %v %q", err, decoded.String())
	}
	for _, l := range strings.Split(body, "\r\n") {
		if len(l) > 76 {
			t.Errorf("line longer than 76 bytes: %q", l)
		}
	}
}

func TestSMTPSenderStartTLS(t *testing.T) {
	cert, roots := selfSigned(t)
	addr, got := fakeRelay(t, cert)
	if err := sender(t, addr, TLSStartTLS, roots).Send(context.Background(), Message{To: []string{"a@example.com"}, Subject: "s", Text: "t"}); err != nil {
		t.Fatal(err)
	}
	if d := <-got; !d.tls {
		t.Fatal("message went in the clear")
	}
	// Without the test root the certificate is refused.
	if err := sender(t, addr, TLSStartTLS, nil).Send(context.Background(), Message{To: []string{"a@example.com"}}); err == nil {
		t.Fatal("untrusted certificate accepted")
	}
	// A relay without STARTTLS is refused rather than downgraded.
	plain, _ := fakeRelay(t, nil)
	err := sender(t, plain, TLSStartTLS, nil).Send(context.Background(), Message{To: []string{"a@example.com"}})
	if err == nil || !strings.Contains(err.Error(), "does not offer STARTTLS") {
		t.Fatalf("downgrade: %v", err)
	}
}

func TestSMTPSenderErrors(t *testing.T) {
	addr, _ := fakeRelay(t, nil)
	s := sender(t, addr, TLSNone, nil)
	if err := s.Send(context.Background(), Message{}); err == nil {
		t.Fatal("no recipients accepted")
	}
	if err := s.Send(context.Background(), Message{To: []string{"not an address"}}); err == nil {
		t.Fatal("bad recipient accepted")
	}
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	closed := ln.Addr().String()
	_ = ln.Close()
	if err := sender(t, closed, TLSNone, nil).Send(context.Background(), Message{To: []string{"a@example.com"}}); err == nil || !strings.Contains(err.Error(), "connect") {
		t.Fatalf("closed port: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	time.Sleep(2 * time.Millisecond)
	if err := s.Send(ctx, Message{To: []string{"a@example.com"}}); err == nil {
		t.Fatal("expired context accepted")
	}
}

func TestSMTPConfigValidate(t *testing.T) {
	good := SMTPConfig{Host: "smtp.example.com", Port: 587, From: "hearthkey@example.com", TLS: TLSStartTLS}
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string]SMTPConfig{
		"port":    {Host: "h", Port: 0, From: "a@b", TLS: TLSNone},
		"no from": {Host: "h", Port: 25, TLS: TLSNone},
		"from":    {Host: "h", Port: 25, From: "nope", TLS: TLSNone},
		"tls":     {Host: "h", Port: 25, From: "a@b", TLS: "ssl"},
	} {
		if err := bad.Validate(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestNewSenderAndLogSender(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	s := NewSender(SMTPConfig{}, log)
	if s.Transport() != "log" {
		t.Fatalf("transport %s", s.Transport())
	}
	if err := s.Send(context.Background(), Message{To: []string{"a@example.com"}, Subject: "Reset", Text: "https://x/reset?t=1"}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"to=[a@example.com]", "subject=Reset", `text="https://x/reset?t=1"`} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("%q missing in %q", want, buf.String())
		}
	}
	if NewSender(SMTPConfig{Host: "h"}, log).Transport() != "smtp" {
		t.Fatal("host set should pick smtp")
	}
}
