package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/audit"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

// A passkey is a WebAuthn credential. It is used three ways: as the second
// step after a password, as the whole sign-in (a discoverable credential with
// user verification is possession plus a biometric or a PIN), and as the
// step-up a sensitive change needs.
//
// What makes a passkey unphishable is that the authenticator signs the origin
// the browser was actually on, against a relying-party id the credential was
// created for. That is also what makes it need a stable HTTPS origin: with
// none, there is nothing to bind to, so passkeys are off and every route here
// says so rather than registering credentials that would be orphaned.
//
// Nothing stored here is secret. The public key, the authenticator's own
// identifiers and its counter are all public by design, so none of it is
// sealed and a database dump yields no credential anybody could present.

const (
	// passkeyRPDisplayName is the name an authenticator shows beside the
	// credential it is about to create. It is the product's name, never an
	// operator's host name, so a person sees the same thing on every install.
	passkeyRPDisplayName = "Hearthkey"
	// passkeyChallengeTag domain-separates the ceremony hash below from every
	// other thing this package hashes.
	passkeyChallengeTag = "hk:webauthn:" //nolint:gosec // a domain-separation tag, not a credential
)

var (
	// ErrPasskeysUnavailable refuses every passkey route on a server that
	// cannot host them: WebAuthn binds a credential to an origin, and there
	// is none to bind to without a public URL that is HTTPS or localhost.
	ErrPasskeysUnavailable = apierr.New("passkeys_unavailable", "this server cannot use passkeys; it needs a public URL over HTTPS")
	// ErrPasskeyNotFound answers an unknown passkey id, and somebody else's
	// alike, so one person learns nothing about another's.
	ErrPasskeyNotFound = apierr.New("passkey_not_found", "no such passkey")
	// ErrPasskeyRegistrationFailed answers an attestation that will not
	// verify. It never says why: a malformed response, a wrong origin, a
	// credential already registered and a missing user verification are one
	// answer, because a client that did the ceremony properly sees none of
	// them and a client that did not learns nothing from which.
	ErrPasskeyRegistrationFailed = apierr.New("passkey_registration_failed", "that passkey could not be registered")
	// ErrPasskeyAssertionFailed answers an assertion that will not verify,
	// for the same reasons and with the same silence.
	ErrPasskeyAssertionFailed = apierr.New("passkey_assertion_failed", "that passkey could not be verified")
)

// RelyingParty is what a passkey is bound to: the id an authenticator scopes
// the credential to, and the origins a browser may have collected the
// ceremony at. The zero value means this server cannot host passkeys.
type RelyingParty struct {
	// ID is the host of the public URL, with no scheme and no port, which is
	// what the specification calls the relying-party id. Changing it orphans
	// every credential registered under the old one.
	ID          string
	DisplayName string
	// Origins are the public URL and, when it is served elsewhere, the web
	// UI's, each as scheme://host[:port].
	Origins []string
}

// NewRelyingParty derives the relying party from the configured URLs. It
// returns the zero value — passkeys off — when there is no public URL, or
// when it is plain HTTP on anything but localhost: WebAuthn runs only in a
// secure context, and a credential bound to an origin a browser will not
// treat as one could never be used.
func NewRelyingParty(publicURL, webURL string) RelyingParty {
	u, err := url.Parse(publicURL)
	if publicURL == "" || err != nil || u.Host == "" {
		return RelyingParty{}
	}
	if u.Scheme != "https" && u.Hostname() != "localhost" {
		return RelyingParty{}
	}
	rp := RelyingParty{ID: u.Hostname(), DisplayName: passkeyRPDisplayName, Origins: []string{originOf(u)}}
	if w, err := url.Parse(webURL); webURL != "" && err == nil && w.Host != "" {
		if origin := originOf(w); origin != rp.Origins[0] {
			rp.Origins = append(rp.Origins, origin)
		}
	}
	return rp
}

// Available reports whether this server can register and verify passkeys.
func (rp RelyingParty) Available() bool { return rp.ID != "" }

// originOf is the origin of a URL: scheme, host and port, and nothing else.
// A path is not part of an origin, and the collected client data of a
// ceremony never carries one.
func originOf(u *url.URL) string { return u.Scheme + "://" + u.Host }

// newWebAuthn builds the library's relying party, or nil when this server
// cannot host passkeys. A configuration it refuses is not fatal: the routes
// answer passkeys_unavailable and everything else runs.
func newWebAuthn(rp RelyingParty) (*webauthn.WebAuthn, error) {
	if !rp.Available() {
		return nil, nil //nolint:nilnil // no relying party and no error is exactly "passkeys are off"
	}
	return webauthn.New(&webauthn.Config{
		RPID:          rp.ID,
		RPDisplayName: rp.DisplayName,
		RPOrigins:     rp.Origins,
		// The server has no policy about authenticator models and does not
		// want the device-identifying data one would carry.
		AttestationPreference: protocol.PreferNoAttestation,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			// A discoverable credential is what lets a passkey be the whole
			// sign-in, and user verification is what makes it two factors.
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification:   protocol.VerificationRequired,
		},
	})
}

// PasskeysAvailable reports whether this server can register and verify
// passkeys, which is what /status and the account page tell a client.
func (s *Service) PasskeysAvailable() bool { return s.rp.Available() }

// RelyingParty returns what passkeys on this server are bound to.
func (s *Service) RelyingParty() RelyingParty { return s.rp }

// passkeyChallengeHash is what auth_challenges.secret_hash holds for a
// WebAuthn ceremony. Such a row is found by its owner or by its id, never by
// a string a client presents, because the ceremony's own challenge is what
// the authenticator signs; the column keeps its NOT NULL and its UNIQUE,
// which here mean one row per ceremony. The tag is domain separation: an
// hkm_ challenge token can never hash to one of these, so no WebAuthn
// ceremony row can be spent as a second step or resolved as a bearer.
func passkeyChallengeHash(challenge string) []byte { return HashToken(passkeyChallengeTag + challenge) }

// passkeyUser is what the library needs to know about a person: the user
// handle it gives the authenticator, two names for display, and the
// credentials already registered.
type passkeyUser struct {
	user        model.User
	credentials []webauthn.Credential
	// credentialRows are the same credentials as this server stores them, so
	// a ceremony that found the person for itself does not read them twice.
	credentialRows []model.UserPasskey
}

// newPasskeyUser is one person as the library sees them, from their rows.
func newPasskeyUser(user model.User, rows []model.UserPasskey) passkeyUser {
	return passkeyUser{user: user, credentials: passkeyCredentials(rows), credentialRows: rows}
}

// WebAuthnID is the user handle. It is the user's id bytes, which is opaque
// and carries nothing personal: an authenticator that stores it, and a
// browser that shows a list of accounts, hold no address.
func (u passkeyUser) WebAuthnID() []byte {
	id := u.user.ID
	return id[:]
}

func (u passkeyUser) WebAuthnName() string        { return u.user.Email }
func (u passkeyUser) WebAuthnDisplayName() string { return u.user.Name() }

func (u passkeyUser) WebAuthnCredentials() []webauthn.Credential { return u.credentials }

// passkeyCredential is one stored row as the library reads it. Only what
// verification needs is kept: the id and public key it checks the signature
// with, the backup-eligible flag it refuses to see change, and the counter it
// compares. Everything else the library persists is attestation data, which
// this server asked not to receive.
func passkeyCredential(row model.UserPasskey) webauthn.Credential {
	c := webauthn.Credential{
		ID:        row.CredentialID,
		PublicKey: row.PublicKey,
		Flags:     webauthn.CredentialFlags{BackupEligible: row.BackupEligible, BackupState: row.BackupState},
		Authenticator: webauthn.Authenticator{
			AAGUID: row.AAGUID,
			//nolint:gosec // the column is CHECKed non-negative and holds what a uint32 counter reported
			SignCount: uint32(row.SignCount),
		},
	}
	for _, t := range row.Transports {
		c.Transport = append(c.Transport, protocol.AuthenticatorTransport(t))
	}
	return c
}

// passkeyCredentials is passkeyCredential over a person's whole list.
func passkeyCredentials(rows []model.UserPasskey) []webauthn.Credential {
	out := make([]webauthn.Credential, 0, len(rows))
	for _, row := range rows {
		out = append(out, passkeyCredential(row))
	}
	return out
}

// passkeySession reads the library's in-flight state back off a challenge. A
// challenge with none is one the client never asked for options on, which is
// the same answer as no challenge at all.
func passkeySession(ch model.AuthChallenge) (*webauthn.SessionData, error) {
	if len(ch.WebauthnSession) == 0 {
		return nil, ErrMFATokenInvalid
	}
	var session webauthn.SessionData
	if err := json.Unmarshal(ch.WebauthnSession, &session); err != nil {
		return nil, fmt.Errorf("read webauthn session: %w", err)
	}
	return &session, nil
}

// storeCeremony writes the state between the two halves of a WebAuthn
// ceremony. It lives in auth_challenges for the reason every other
// half-finished sign-in does: nothing about it may be resolvable as a
// session. Issuing one for the same person and purpose voids the one before
// it, so starting again replaces rather than adds.
func (s *Service) storeCeremony(ctx context.Context, userID *uuid.UUID, purpose model.ChallengePurpose, session *webauthn.SessionData) (model.AuthChallenge, error) {
	raw, err := json.Marshal(session)
	if err != nil {
		return model.AuthChallenge{}, fmt.Errorf("store webauthn session: %w", err)
	}
	ch, err := s.st.CreateAuthChallenge(ctx, store.NewAuthChallenge{
		UserID: userID, Purpose: purpose, SecretHash: passkeyChallengeHash(session.Challenge),
		WebauthnSession: raw, ExpiresAt: s.now().Add(MFAChallengeTTL),
	})
	if err != nil {
		return model.AuthChallenge{}, fmt.Errorf("store challenge: %w", err)
	}
	return ch, nil
}

// Passkeys lists what the caller has registered.
func (s *Service) Passkeys(ctx context.Context, c Caller) ([]model.UserPasskey, error) {
	if c.User == nil {
		return nil, ErrForbidden
	}
	if !s.rp.Available() {
		return nil, ErrPasskeysUnavailable
	}
	rows, err := s.st.ListPasskeys(ctx, c.User.ID)
	if err != nil {
		return nil, fmt.Errorf("list passkeys: %w", err)
	}
	return rows, nil
}

// BeginPasskeyRegistration returns the creation options a browser hands to an
// authenticator. Attestation is asked for as "none", a discoverable
// credential with user verification is required, and the credentials already
// registered are excluded so one authenticator cannot hold two.
func (s *Service) BeginPasskeyRegistration(ctx context.Context, c Caller) (*protocol.CredentialCreation, error) {
	if c.User == nil {
		return nil, ErrForbidden
	}
	if s.wa == nil {
		return nil, ErrPasskeysUnavailable
	}
	creation, session, err := s.beginRegistration(ctx, *c.User)
	if err != nil {
		return nil, err
	}
	if _, err := s.storeCeremony(ctx, &c.User.ID, model.ChallengePasskeyRegister, session); err != nil {
		return nil, err
	}
	s.log.Info("passkey registration started", "user", c.User.ID)
	return creation, nil
}

// beginRegistration is the ceremony both registration paths start: attestation
// asked for as "none", a discoverable credential with user verification
// required, and the credentials already registered excluded so one
// authenticator cannot hold two. Where the state is kept is the caller's:
// its own challenge on the account page, the sign-in's own during enrolment.
func (s *Service) beginRegistration(ctx context.Context, user model.User) (*protocol.CredentialCreation, *webauthn.SessionData, error) {
	rows, err := s.st.ListPasskeys(ctx, user.ID)
	if err != nil {
		return nil, nil, fmt.Errorf("list passkeys: %w", err)
	}
	u := newPasskeyUser(user, rows)
	creation, session, err := s.wa.BeginRegistration(u,
		webauthn.WithConveyancePreference(protocol.PreferNoAttestation),
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
		webauthn.WithExclusions(webauthn.Credentials(u.credentials).CredentialDescriptors()),
	)
	if err != nil {
		return nil, nil, fmt.Errorf("begin passkey registration: %w", err)
	}
	return creation, session, nil
}

// BeginEnrolPasskey returns the creation options for setting a passkey up
// inside the login flow. The ceremony hangs off the mfa_enroll challenge the
// password step left behind rather than a challenge of its own, so the attempt
// budget and the expiry are that step's, and asking again replaces the
// ceremony rather than adding one.
func (s *Service) BeginEnrolPasskey(ctx context.Context, mfaToken string) (*protocol.CredentialCreation, error) {
	if s.wa == nil {
		return nil, ErrPasskeysUnavailable
	}
	ch, user, err := s.liveChallenge(ctx, mfaToken, model.ChallengeMFAEnroll)
	if err != nil {
		return nil, err
	}
	creation, session, err := s.beginRegistration(ctx, user)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(session)
	if err != nil {
		return nil, fmt.Errorf("store webauthn session: %w", err)
	}
	if err := s.st.SetAuthChallengeWebauthnSession(ctx, ch.ID, raw); err != nil {
		return nil, ErrMFATokenInvalid
	}
	s.log.Info("passkey enrolment started", "user", user.ID)
	return creation, nil
}

// CompleteEnrolPasskey finishes that enrolment: the attestation is verified
// against the sign-in's own ceremony, the credential is stored, the challenge
// is spent and the session the password step withheld is issued with the ten
// recovery codes the first factor earns. An attestation that will not verify
// costs one of the challenge's five attempts, as a wrong code does.
func (s *Service) CompleteEnrolPasskey(ctx context.Context, mfaToken string, credential []byte, name string, o Origin) (LoginResult, []string, error) {
	if s.wa == nil {
		return LoginResult{}, nil, ErrPasskeysUnavailable
	}
	name, err := passkeyName(name)
	if err != nil {
		return LoginResult{}, nil, err
	}
	res, err := s.complete(ctx, mfaToken, model.ChallengeMFAEnroll, secondStep{
		method: model.AuthPasskey, invalid: ErrPasskeyRegistrationFailed,
		verify: func(ctx context.Context, ch model.AuthChallenge, user model.User, _ time.Time) (bool, error) {
			return s.registerPasskey(ctx, ch, user, credential, name)
		},
	}, o)
	if err != nil {
		return LoginResult{}, nil, err
	}
	c := userCaller(res.User)
	s.record(ctx, c.Principal, c.Name(), audit.AccountPasskeyAdded)
	s.log.Info("passkey registered", "user", res.User.ID, "during", "login")
	codes, err := s.firstRecoveryCodes(ctx, c)
	if err != nil {
		return LoginResult{}, nil, err
	}
	return res, codes, nil
}

// registerPasskey verifies one attestation against a ceremony and stores the
// credential. It reports false for everything that will not verify — a
// malformed response, a refused attestation, a credential already registered —
// so the caller counts an attempt and answers passkey_registration_failed
// without saying which.
func (s *Service) registerPasskey(ctx context.Context, ch model.AuthChallenge, user model.User, credential []byte, name string) (bool, error) {
	session, err := passkeySession(ch)
	if err != nil {
		return false, err
	}
	rows, err := s.st.ListPasskeys(ctx, user.ID)
	if err != nil {
		return false, fmt.Errorf("list passkeys: %w", err)
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(credential)
	if err != nil {
		s.log.Warn("passkey registration response unreadable", "user", user.ID, "err", err)
		return false, nil
	}
	cred, err := s.wa.CreateCredential(newPasskeyUser(user, rows), *session, parsed)
	if err != nil {
		s.log.Warn("passkey attestation refused", "user", user.ID, "err", err)
		return false, nil
	}
	switch _, err := s.st.CreatePasskey(ctx, store.NewPasskey{
		UserID: user.ID, CredentialID: cred.ID, PublicKey: cred.PublicKey,
		SignCount: int64(cred.Authenticator.SignCount), AAGUID: cred.Authenticator.AAGUID,
		Transports:     transportStrings(cred.Transport),
		BackupEligible: cred.Flags.BackupEligible, BackupState: cred.Flags.BackupState,
		Name: name,
	}); {
	case errors.Is(err, store.ErrConflict):
		// excludeCredentials is what should have stopped this; an
		// authenticator that ignored it is refused rather than moved.
		s.log.Warn("passkey already registered", "user", user.ID)
		return false, nil
	case err != nil:
		return false, fmt.Errorf("store passkey: %w", err)
	}
	return true, nil
}

// FinishPasskeyRegistration verifies the attestation and stores the
// credential. When it is the person's first factor of any kind the ten
// recovery codes come back with it, shown once; when it is not, none are
// issued and the answer carries none.
func (s *Service) FinishPasskeyRegistration(ctx context.Context, c Caller, credential []byte, name string) (model.UserPasskey, []string, error) {
	if c.User == nil {
		return model.UserPasskey{}, nil, ErrForbidden
	}
	if s.wa == nil {
		return model.UserPasskey{}, nil, ErrPasskeysUnavailable
	}
	name, err := passkeyName(name)
	if err != nil {
		return model.UserPasskey{}, nil, err
	}
	now := s.now()
	ch, err := s.st.GetLiveAuthChallengeForUser(ctx, c.User.ID, model.ChallengePasskeyRegister, MFAMaxAttempts, now)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return model.UserPasskey{}, nil, ErrMFATokenInvalid
	case err != nil:
		return model.UserPasskey{}, nil, fmt.Errorf("get challenge: %w", err)
	}
	session, err := passkeySession(ch)
	if err != nil {
		return model.UserPasskey{}, nil, err
	}
	rows, err := s.st.ListPasskeys(ctx, c.User.ID)
	if err != nil {
		return model.UserPasskey{}, nil, fmt.Errorf("list passkeys: %w", err)
	}
	u := newPasskeyUser(*c.User, rows)

	parsed, err := protocol.ParseCredentialCreationResponseBytes(credential)
	if err != nil {
		s.log.Warn("passkey registration response unreadable", "user", c.User.ID, "err", err)
		return model.UserPasskey{}, nil, ErrPasskeyRegistrationFailed
	}
	cred, err := s.wa.CreateCredential(u, *session, parsed)
	if err != nil {
		s.log.Warn("passkey attestation refused", "user", c.User.ID, "err", err)
		return model.UserPasskey{}, nil, ErrPasskeyRegistrationFailed
	}
	// The ceremony is spent only once the attestation has been accepted, so a
	// client that retries after a malformed response keeps its options.
	if err := s.st.ConsumeAuthChallenge(ctx, ch.ID, now); err != nil {
		return model.UserPasskey{}, nil, ErrMFATokenInvalid
	}

	row, err := s.st.CreatePasskey(ctx, store.NewPasskey{
		UserID: c.User.ID, CredentialID: cred.ID, PublicKey: cred.PublicKey,
		SignCount: int64(cred.Authenticator.SignCount), AAGUID: cred.Authenticator.AAGUID,
		Transports:     transportStrings(cred.Transport),
		BackupEligible: cred.Flags.BackupEligible, BackupState: cred.Flags.BackupState,
		Name: name,
	})
	switch {
	case errors.Is(err, store.ErrConflict):
		// excludeCredentials is what should have stopped this; an
		// authenticator that ignored it is refused rather than moved.
		s.log.Warn("passkey already registered", "user", c.User.ID)
		return model.UserPasskey{}, nil, ErrPasskeyRegistrationFailed
	case err != nil:
		return model.UserPasskey{}, nil, fmt.Errorf("store passkey: %w", err)
	}
	s.record(ctx, c.Principal, c.Name(), audit.AccountPasskeyAdded)
	s.log.Info("passkey registered", "user", c.User.ID, "passkey", row.ID, "synced", row.BackupState)

	// Recovery codes are issued when the first factor of any kind is added,
	// and only then: a person who already holds a set keeps it.
	n, err := s.st.CountRecoveryCodes(ctx, c.User.ID)
	if err != nil {
		return model.UserPasskey{}, nil, fmt.Errorf("count recovery codes: %w", err)
	}
	if n > 0 {
		return row, nil, nil
	}
	codes, err := s.newRecoveryCodes(ctx, c)
	if err != nil {
		return model.UserPasskey{}, nil, err
	}
	return row, codes, nil
}

// RenamePasskey changes what one of the caller's own passkeys is called.
func (s *Service) RenamePasskey(ctx context.Context, c Caller, id uuid.UUID, name string) (model.UserPasskey, error) {
	if c.User == nil {
		return model.UserPasskey{}, ErrForbidden
	}
	if !s.rp.Available() {
		return model.UserPasskey{}, ErrPasskeysUnavailable
	}
	name, err := model.NormalizeName(name)
	if err != nil {
		return model.UserPasskey{}, err
	}
	row, err := s.st.RenamePasskey(ctx, c.User.ID, id, name)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return model.UserPasskey{}, ErrPasskeyNotFound
	case err != nil:
		return model.UserPasskey{}, fmt.Errorf("rename passkey: %w", err)
	}
	s.record(ctx, c.Principal, c.Name(), audit.AccountPasskeyRenamed)
	s.log.Info("passkey renamed", "user", c.User.ID, "passkey", row.ID)
	return row, nil
}

// DeletePasskey removes one of the caller's own passkeys. Removing the last
// factor turns two-step verification off, which takes the recovery codes with
// it: they are the way back to a factor, not a factor of their own, and it is
// refused while the instance policy applies to this person.
func (s *Service) DeletePasskey(ctx context.Context, c Caller, id uuid.UUID) error {
	if c.User == nil {
		return ErrForbidden
	}
	if !s.rp.Available() {
		return ErrPasskeysUnavailable
	}
	// What the policy says is asked only about a credential that is really
	// there, so somebody else's id and an unknown one still answer
	// passkey_not_found rather than naming a factor this person holds.
	f, err := s.factors(ctx, c.User.ID)
	if err != nil {
		return err
	}
	rows, err := s.st.ListPasskeys(ctx, c.User.ID)
	if err != nil {
		return fmt.Errorf("list passkeys: %w", err)
	}
	if !slices.ContainsFunc(rows, func(row model.UserPasskey) bool { return row.ID == id }) {
		return ErrPasskeyNotFound
	}
	keeps := f.Passkeys > 1 || (f.TOTP != nil && f.TOTP.Confirmed())
	if err := s.refuseLastFactorRemoval(ctx, c.User.ID, keeps); err != nil {
		return err
	}
	switch err := s.st.DeletePasskey(ctx, c.User.ID, id); {
	case errors.Is(err, store.ErrNotFound):
		return ErrPasskeyNotFound
	case err != nil:
		return fmt.Errorf("delete passkey: %w", err)
	}
	if err := s.dropLastFactor(ctx, c); err != nil {
		return err
	}
	s.record(ctx, c.Principal, c.Name(), audit.AccountPasskeyRemoved)
	s.log.Info("passkey removed", "user", c.User.ID, "passkey", id)
	return nil
}

// BeginPasskeyMFA returns the assertion options for the second step of a
// sign-in that is already half done. The challenge the password step left
// behind carries the ceremony, so the attempt budget and the expiry are the
// ones that step set; asking again replaces the ceremony rather than adding
// a challenge.
func (s *Service) BeginPasskeyMFA(ctx context.Context, mfaToken string) (*protocol.CredentialAssertion, error) {
	if s.wa == nil {
		return nil, ErrPasskeysUnavailable
	}
	ch, user, err := s.liveChallenge(ctx, mfaToken, model.ChallengeMFALogin)
	if err != nil {
		return nil, err
	}
	rows, err := s.st.ListPasskeys(ctx, user.ID)
	if err != nil {
		return nil, fmt.Errorf("list passkeys: %w", err)
	}
	if len(rows) == 0 {
		return nil, ErrMFAMethodUnavailable
	}
	assertion, session, err := s.wa.BeginLogin(newPasskeyUser(user, rows))
	if err != nil {
		return nil, fmt.Errorf("begin passkey assertion: %w", err)
	}
	raw, err := json.Marshal(session)
	if err != nil {
		return nil, fmt.Errorf("store webauthn session: %w", err)
	}
	if err := s.st.SetAuthChallengeWebauthnSession(ctx, ch.ID, raw); err != nil {
		return nil, ErrMFATokenInvalid
	}
	return assertion, nil
}

// CompletePasskeyMFA finishes a sign-in with a passkey as the second step.
// Every failure costs one of the challenge's five attempts and goes through
// the credential limiter, exactly as a wrong authenticator code does.
func (s *Service) CompletePasskeyMFA(ctx context.Context, mfaToken string, credential []byte, o Origin) (LoginResult, error) {
	if s.wa == nil {
		return LoginResult{}, ErrPasskeysUnavailable
	}
	return s.complete(ctx, mfaToken, model.ChallengeMFALogin, secondStep{
		method: model.AuthPasskey, invalid: ErrPasskeyAssertionFailed,
		verify: func(ctx context.Context, ch model.AuthChallenge, user model.User, now time.Time) (bool, error) {
			return s.verifyAssertion(ctx, ch, user, credential, now)
		},
	}, o)
}

// BeginPasskeyLogin returns the options for a sign-in with no password and no
// email: an empty credential list, so the browser offers whatever discoverable
// credential it holds for this relying party, and user verification required,
// which is what makes the one credential two factors. The challenge it leaves
// behind names nobody until the assertion does.
func (s *Service) BeginPasskeyLogin(ctx context.Context) (uuid.UUID, *protocol.CredentialAssertion, error) {
	if s.wa == nil {
		return uuid.Nil, nil, ErrPasskeysUnavailable
	}
	assertion, session, err := s.wa.BeginDiscoverableLogin()
	if err != nil {
		return uuid.Nil, nil, fmt.Errorf("begin passkey login: %w", err)
	}
	ch, err := s.storeCeremony(ctx, nil, model.ChallengePasskeyLogin, session)
	if err != nil {
		return uuid.Nil, nil, err
	}
	return ch.ID, assertion, nil
}

// CompletePasskeyLogin verifies a discoverable assertion, finds the person
// from the credential and the user handle, and issues the session. The
// challenge id the client sends back is a lookup handle and nothing more: it
// authenticates nothing on its own, it is single use, it expires with the
// challenge, and the assertion it names is bound to the origin and the
// relying-party id the ceremony was begun with.
func (s *Service) CompletePasskeyLogin(ctx context.Context, challengeID uuid.UUID, credential []byte, o Origin) (LoginResult, error) {
	if s.wa == nil {
		return LoginResult{}, ErrPasskeysUnavailable
	}
	now := s.now()
	ch, err := s.st.GetLiveAuthChallengeByID(ctx, challengeID, model.ChallengePasskeyLogin, MFAMaxAttempts, now)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return LoginResult{}, ErrMFATokenInvalid
	case err != nil:
		return LoginResult{}, fmt.Errorf("get challenge: %w", err)
	}
	session, err := passkeySession(ch)
	if err != nil {
		return LoginResult{}, err
	}

	var (
		user model.User
		row  model.UserPasskey
	)
	// The limiter is keyed on the challenge rather than on a person, because
	// nobody is named until the assertion verifies: it serialises attempts on
	// one ceremony and keeps the address budget the password step uses.
	err = s.checkCredential(ctx, passkeyChallengeTag+challengeID.String(), o.Addr, func(ctx context.Context) (bool, error) {
		parsed, err := protocol.ParseCredentialRequestResponseBytes(credential)
		if err != nil {
			s.log.Warn("passkey assertion unreadable", "addr", o.Addr, "err", err)
			return false, nil
		}
		found, cred, err := s.wa.ValidatePasskeyLogin(s.passkeyOwner(ctx), *session, parsed)
		if err != nil {
			s.log.Warn("passkey assertion refused", "addr", o.Addr, "err", err)
			return false, nil
		}
		owner, ok := found.(passkeyUser)
		if !ok {
			return false, fmt.Errorf("passkey login returned %T", found)
		}
		user = owner.user
		stored, ok := findPasskey(owner.credentialRows, cred.ID)
		if !ok {
			return false, nil
		}
		row = stored
		return s.spendPasskey(ctx, stored, cred, now)
	})
	switch {
	case errors.Is(err, ErrInvalidCredentials):
		return LoginResult{}, s.failChallenge(ctx, ch, ErrPasskeyAssertionFailed)
	case err != nil:
		return LoginResult{}, err
	}
	if err := s.st.ConsumeAuthChallenge(ctx, ch.ID, now); err != nil {
		return LoginResult{}, ErrMFATokenInvalid
	}

	// A discoverable credential with user verification is possession plus a
	// biometric or a PIN, so this session proved a second step and says so.
	sess, err := s.issueFrom(ctx, newToken{
		Principal:   model.Principal{Type: model.PrincipalUser, ID: user.ID},
		Kind:        model.TokenBrowser,
		Origin:      o,
		AuthMethods: model.AuthMethods{model.AuthPasskey},
		MFAAt:       &now,
	}, now, now.Add(SessionTTL))
	if err != nil {
		return LoginResult{}, err
	}
	if err := s.st.TouchUserLogin(ctx, user.ID, now); err != nil {
		return LoginResult{}, fmt.Errorf("record login: %w", err)
	}
	user.LastLoginAt = &now
	s.log.Info("login", "user", user.ID, "method", model.AuthPasskey, "passkey", row.ID, "addr", o.Addr)
	return LoginResult{User: user, Session: sess}, nil
}

// passkeyOwner is the handler a discoverable sign-in finds the person with:
// the credential id names the row, the user handle must be that row's owner,
// and somebody who can no longer sign in is refused here rather than after a
// session has been made. Its errors reach the caller only as a refused
// assertion, so none of them says whether an account exists.
func (s *Service) passkeyOwner(ctx context.Context) webauthn.DiscoverableUserHandler {
	return func(rawID, userHandle []byte) (webauthn.User, error) {
		row, err := s.st.GetPasskeyByCredentialID(ctx, rawID)
		switch {
		case errors.Is(err, store.ErrNotFound):
			return nil, errors.New("no such credential")
		case err != nil:
			return nil, fmt.Errorf("look up passkey: %w", err)
		}
		handle, err := uuid.FromBytes(userHandle)
		if err != nil || handle != row.UserID {
			return nil, errors.New("the user handle does not name the owner of this credential")
		}
		user, err := s.st.GetUser(ctx, row.UserID)
		switch {
		case errors.Is(err, store.ErrNotFound):
			return nil, errors.New("no such user")
		case err != nil:
			return nil, fmt.Errorf("get user: %w", err)
		case !user.CanSignIn():
			return nil, errors.New("this account cannot sign in")
		}
		rows, err := s.st.ListPasskeys(ctx, row.UserID)
		if err != nil {
			return nil, fmt.Errorf("list passkeys: %w", err)
		}
		return newPasskeyUser(user, rows), nil
	}
}

// BeginPasskeyStepUp returns the assertion options for re-proving this
// session with a passkey.
func (s *Service) BeginPasskeyStepUp(ctx context.Context, c Caller) (*protocol.CredentialAssertion, error) {
	if c.User == nil {
		return nil, ErrForbidden
	}
	if s.wa == nil {
		return nil, ErrPasskeysUnavailable
	}
	rows, err := s.st.ListPasskeys(ctx, c.User.ID)
	if err != nil {
		return nil, fmt.Errorf("list passkeys: %w", err)
	}
	if len(rows) == 0 {
		return nil, ErrMFAMethodUnavailable
	}
	assertion, session, err := s.wa.BeginLogin(newPasskeyUser(*c.User, rows))
	if err != nil {
		return nil, fmt.Errorf("begin passkey assertion: %w", err)
	}
	if _, err := s.storeCeremony(ctx, &c.User.ID, model.ChallengeStepUp, session); err != nil {
		return nil, err
	}
	return assertion, nil
}

// CompletePasskeyStepUp re-proves the session with a passkey and records the
// moment on the session row, so the window belongs to this device and not to
// the account, exactly as the password path does.
func (s *Service) CompletePasskeyStepUp(ctx context.Context, c Caller, credential []byte, addr string) (time.Time, error) {
	if c.User == nil {
		return time.Time{}, ErrForbidden
	}
	if s.wa == nil {
		return time.Time{}, ErrPasskeysUnavailable
	}
	now := s.now()
	ch, err := s.st.GetLiveAuthChallengeForUser(ctx, c.User.ID, model.ChallengeStepUp, MFAMaxAttempts, now)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return time.Time{}, ErrMFATokenInvalid
	case err != nil:
		return time.Time{}, fmt.Errorf("get challenge: %w", err)
	}
	err = s.checkCredential(ctx, c.User.Email, addr, func(ctx context.Context) (bool, error) {
		return s.verifyAssertion(ctx, ch, *c.User, credential, now)
	})
	switch {
	case errors.Is(err, ErrInvalidCredentials):
		s.log.Warn("step-up refused on the passkey", "user", c.User.ID, "addr", addr)
		return time.Time{}, s.failChallenge(ctx, ch, ErrPasskeyAssertionFailed)
	case err != nil:
		return time.Time{}, err
	}
	if err := s.st.ConsumeAuthChallenge(ctx, ch.ID, now); err != nil {
		return time.Time{}, ErrMFATokenInvalid
	}
	if err := s.st.MarkAccessTokenSteppedUp(ctx, c.Token.ID, now); err != nil {
		return time.Time{}, fmt.Errorf("record step-up: %w", err)
	}
	s.record(ctx, c.Principal, c.Name(), audit.AccountSteppedUp)
	s.log.Info("session stepped up", "user", c.User.ID, "session", c.Token.ID, "method", model.AuthPasskey)
	return now.Add(StepUpWindow), nil
}

// verifyAssertion checks one assertion against a known person's credentials
// and, when it passes, records the use. It reports false for every assertion
// that will not verify and an error only for a real failure, so the caller
// counts an attempt rather than answering 500.
func (s *Service) verifyAssertion(ctx context.Context, ch model.AuthChallenge, user model.User, credential []byte, now time.Time) (bool, error) {
	session, err := passkeySession(ch)
	if err != nil {
		return false, err
	}
	rows, err := s.st.ListPasskeys(ctx, user.ID)
	if err != nil {
		return false, fmt.Errorf("list passkeys: %w", err)
	}
	if len(rows) == 0 {
		return false, ErrMFAMethodUnavailable
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(credential)
	if err != nil {
		s.log.Warn("passkey assertion unreadable", "user", user.ID, "err", err)
		return false, nil
	}
	cred, err := s.wa.ValidateLogin(newPasskeyUser(user, rows), *session, parsed)
	if err != nil {
		s.log.Warn("passkey assertion refused", "user", user.ID, "err", err)
		return false, nil
	}
	row, ok := findPasskey(rows, cred.ID)
	if !ok {
		return false, nil
	}
	return s.spendPasskey(ctx, row, cred, now)
}

// spendPasskey records one accepted assertion. A counter that did not move
// forward is the specification's clone signal — at least two copies of the
// private key may exist — and is logged and refused rather than scored;
// losing the credential is the safe side of that guess.
func (s *Service) spendPasskey(ctx context.Context, row model.UserPasskey, cred *webauthn.Credential, now time.Time) (bool, error) {
	if cred.Authenticator.CloneWarning {
		s.log.Warn("passkey sign count went backwards; refusing the assertion",
			"user", row.UserID, "passkey", row.ID, "stored", row.SignCount)
		return false, nil
	}
	switch err := s.st.UsePasskey(ctx, row.ID, int64(cred.Authenticator.SignCount), cred.Flags.BackupState, now); {
	case errors.Is(err, store.ErrNotFound):
		// The counter moved between the check and the write, which is one
		// assertion presented twice at once.
		s.log.Warn("passkey assertion replayed", "user", row.UserID, "passkey", row.ID)
		return false, nil
	case err != nil:
		return false, fmt.Errorf("record passkey use: %w", err)
	}
	return true, nil
}

// findPasskey is the row the library verified against, by credential id.
func findPasskey(rows []model.UserPasskey, credentialID []byte) (model.UserPasskey, bool) {
	for _, row := range rows {
		if bytes.Equal(row.CredentialID, credentialID) {
			return row, true
		}
	}
	return model.UserPasskey{}, false
}

// transportStrings is how the authenticator said it can be reached, as the
// text[] column holds it.
func transportStrings(transports []protocol.AuthenticatorTransport) []string {
	out := make([]string, 0, len(transports))
	for _, t := range transports {
		out = append(out, string(t))
	}
	return out
}

// passkeyName normalises what a person called their passkey. An empty name
// takes a default rather than failing: the authenticator has already made the
// credential by the time this route runs, and refusing over a cosmetic field
// would leave it stranded there.
func passkeyName(name string) (string, error) {
	normalized, err := model.NormalizeName(name)
	if errors.Is(err, model.ErrNameEmpty) {
		return "Passkey", nil
	}
	return normalized, err
}
