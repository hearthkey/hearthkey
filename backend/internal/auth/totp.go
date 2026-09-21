package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238's PRF; every authenticator app implements SHA-1 and nothing else reliably
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// The authenticator parameters, RFC 6238 with the values every app supports:
// SHA-1, six digits, thirty seconds, one step of tolerance either side. They
// are not configurable, because a server that chose otherwise would be one
// most phones could not enrol.
const (
	// TOTPDigits is how many digits a code has.
	TOTPDigits = 6
	// TOTPPeriod is the length of one time step.
	TOTPPeriod = 30 * time.Second
	// TOTPSkew is how many steps either side of the current one are accepted,
	// which is what tolerates a phone whose clock has drifted.
	TOTPSkew = 1
	// totpSecretBytes is the shared secret's length. RFC 4226 requires at
	// least 128 bits and recommends 160, which is SHA-1's output size.
	totpSecretBytes = 20
	// totpIssuer is the label an authenticator app files the account under.
	totpIssuer = "Hearthkey"
)

// base32NoPad is the alphabet an otpauth secret is written in: RFC 4648
// base32, upper case, without padding, which is what every authenticator app
// reads and what a person types when a camera is not available.
var base32NoPad = base32.StdEncoding.WithPadding(base32.NoPadding)

// newTOTPSecret returns a fresh shared secret.
func newTOTPSecret() ([]byte, error) {
	secret := make([]byte, totpSecretBytes)
	if _, err := rand.Read(secret); err != nil {
		return nil, fmt.Errorf("generate totp secret: %w", err)
	}
	return secret, nil
}

// encodeTOTPSecret is the secret as an authenticator app takes it.
func encodeTOTPSecret(secret []byte) string { return base32NoPad.EncodeToString(secret) }

// totpStep is the RFC 6238 time step a moment falls in: the Unix time divided
// by the period, counted from the zero epoch the RFC uses.
func totpStep(at time.Time) int64 { return at.Unix() / int64(TOTPPeriod/time.Second) }

// totpCode is RFC 4226's HOTP over the step, truncated to digits places. It
// is exported to no one: a caller compares through totpMatch, which is
// constant-time.
func totpCode(secret []byte, step int64, digits int) string {
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(step)) //nolint:gosec // a step is never negative: time.Unix()/30
	mac := hmac.New(sha1.New, secret)
	mac.Write(counter[:])
	sum := mac.Sum(nil)

	// Dynamic truncation, RFC 4226 section 5.3: the low nibble of the last
	// byte picks where the four-byte window starts.
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	mod := uint32(1)
	for range digits {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", digits, value%mod)
}

// normalizeTOTPCode reduces what a person typed to its digits: apps and
// password managers show a code as "492 031" and people paste the space.
func normalizeTOTPCode(typed string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' {
			return -1
		}
		return r
	}, typed)
}

// totpMatch reports whether typed is the code for this step, compared in
// constant time so the comparison itself says nothing about how close it was.
func totpMatch(secret []byte, step int64, typed string) bool {
	want := totpCode(secret, step, TOTPDigits)
	return subtle.ConstantTimeCompare([]byte(want), []byte(typed)) == 1
}

// verifyTOTP checks a typed code against the steps around at and returns the
// step it belonged to. after is the last step this authenticator accepted, and
// anything at or before it is refused, so a code cannot be replayed inside its
// own window even before the store writes the new one; pass 0 when nothing has
// been accepted yet.
//
// Every candidate step is tried whatever the outcome, so the time taken does
// not say which one matched.
func verifyTOTP(secret []byte, typed string, at time.Time, after int64) (step int64, ok bool) {
	typed = normalizeTOTPCode(typed)
	if len(typed) != TOTPDigits {
		return 0, false
	}
	now := totpStep(at)
	for candidate := now - TOTPSkew; candidate <= now+TOTPSkew; candidate++ {
		if totpMatch(secret, candidate, typed) && candidate > after {
			step, ok = candidate, true
		}
	}
	return step, ok
}

// otpauthURI is the string an authenticator app scans or takes by hand. The
// label is the issuer and the account, which is the convention every app
// expects; the browser draws the QR code from this, so the server never
// renders the secret into an image.
func otpauthURI(secret []byte, email string) string {
	// The colon between the issuer and the account is part of the label's
	// grammar and stays; everything in the address is percent-encoded, the "@"
	// included, which url.PathEscape leaves alone because a path may hold one.
	label := url.PathEscape(totpIssuer) + ":" + strings.ReplaceAll(url.PathEscape(email), "@", "%40")
	q := url.Values{
		"secret":    {encodeTOTPSecret(secret)},
		"issuer":    {totpIssuer},
		"algorithm": {"SHA1"},
		"digits":    {fmt.Sprint(TOTPDigits)},
		"period":    {fmt.Sprint(int(TOTPPeriod / time.Second))},
	}
	return "otpauth://totp/" + label + "?" + q.Encode()
}
