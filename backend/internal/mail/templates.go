package mail

import (
	"fmt"
	"time"
)

// Template renders a typed set of parameters into the message to send.
// Name identifies it for the audit log and the mail-attempts metric
// (both fixed enumerations), so a template always names itself rather
// than being guessed from its rendered text.
type Template interface {
	Name() string
	Render() Message
}

// expiry formats a token's expiry for a plain-text message: human
// readable and always UTC, so a golden file does not depend on where the
// server runs.
func expiry(t time.Time) string {
	return t.UTC().Format("2 January 2006 at 15:04 UTC")
}

// InvitationParams renders the message an invited person receives.
type InvitationParams struct {
	InviterName string
	// Organization is the name of the organization the account belongs to,
	// empty for an instance-level one.
	Organization string
	Link         string
	ExpiresAt    time.Time
}

// Name identifies this template for the audit log and the mail-attempts metric.
func (InvitationParams) Name() string { return "invitation" }

// Render renders the invitation message.
func (p InvitationParams) Render() Message {
	if p.Organization != "" {
		return Message{
			Subject: "You're invited to " + p.Organization + " on Hearthkey",
			Text: fmt.Sprintf(
				"%s has invited you to join %s on Hearthkey. Your account will belong to %s.\n\nAccept your invitation:\n%s\n\nThis link expires %s.\n",
				p.InviterName, p.Organization, p.Organization, p.Link, expiry(p.ExpiresAt)),
		}
	}
	return Message{
		Subject: "You're invited to Hearthkey",
		Text: fmt.Sprintf(
			"%s has invited you to join Hearthkey.\n\nAccept your invitation:\n%s\n\nThis link expires %s.\n",
			p.InviterName, p.Link, expiry(p.ExpiresAt)),
	}
}

// PasswordResetParams renders the message a password-reset request sends.
type PasswordResetParams struct {
	Link      string
	ExpiresAt time.Time
}

// Name identifies this template for the audit log and the mail-attempts metric.
func (PasswordResetParams) Name() string { return "password_reset" }

// Render renders the password-reset message.
func (p PasswordResetParams) Render() Message {
	return Message{
		Subject: "Reset your Hearthkey password",
		Text: fmt.Sprintf(
			"A password reset was requested for your Hearthkey account.\n\nReset your password:\n%s\n\nThis link expires %s.\n\nIf you did not request this, you can ignore this message.\n",
			p.Link, expiry(p.ExpiresAt)),
	}
}

// EmailConfirmParams renders the message sent to a new address to confirm
// an email change.
type EmailConfirmParams struct {
	Link      string
	ExpiresAt time.Time
}

// Name identifies this template for the audit log and the mail-attempts metric.
func (EmailConfirmParams) Name() string { return "email_confirm" }

// Render renders the email-confirmation message.
func (p EmailConfirmParams) Render() Message {
	return Message{
		Subject: "Confirm your Hearthkey email address",
		Text: fmt.Sprintf(
			"Confirm this address for your Hearthkey account:\n%s\n\nThis link expires %s.\n\nIf you did not request this, you can ignore this message.\n",
			p.Link, expiry(p.ExpiresAt)),
	}
}

// PasswordChangedParams renders the notice sent after a password change.
// It never carries a link.
type PasswordChangedParams struct{}

// Name identifies this template for the audit log and the mail-attempts metric.
func (PasswordChangedParams) Name() string { return "password_changed" }

// Render renders the password-changed notice.
func (PasswordChangedParams) Render() Message {
	return Message{
		Subject: "Your Hearthkey password was changed",
		Text:    "The password on your Hearthkey account was just changed.\n\nIf this wasn't you, contact your administrator immediately.\n",
	}
}

// EmailChangeRequestedParams renders the notice sent to the old address
// when an email change is requested. It never carries a link.
type EmailChangeRequestedParams struct {
	NewEmail string
}

// Name identifies this template for the audit log and the mail-attempts metric.
func (EmailChangeRequestedParams) Name() string { return "email_change_requested" }

// Render renders the email-change-requested notice.
func (p EmailChangeRequestedParams) Render() Message {
	return Message{
		Subject: "Hearthkey email change requested",
		Text: fmt.Sprintf(
			"A request was made to change the email on your Hearthkey account to %s.\n\nIf this wasn't you, contact your administrator immediately.\n",
			p.NewEmail),
	}
}

// EmailChangedParams renders the notice sent once an email change has
// taken effect. It never carries a link.
type EmailChangedParams struct {
	NewEmail string
}

// Name identifies this template for the audit log and the mail-attempts metric.
func (EmailChangedParams) Name() string { return "email_changed" }

// Render renders the email-changed notice.
func (p EmailChangedParams) Render() Message {
	return Message{
		Subject: "Your Hearthkey email address was changed",
		Text: fmt.Sprintf(
			"The email on your Hearthkey account was changed to %s.\n\nIf this wasn't you, contact your administrator immediately.\n",
			p.NewEmail),
	}
}

// MFAResetParams renders the notice sent when an administrator resets a
// user's two-step verification. It never carries a link.
type MFAResetParams struct{}

// Name identifies this template for the audit log and the mail-attempts metric.
func (MFAResetParams) Name() string { return "mfa_reset" }

// Render renders the two-step-verification-reset notice.
func (MFAResetParams) Render() Message {
	return Message{
		Subject: "Two-step verification was reset on your Hearthkey account",
		Text:    "Two-step verification was reset on your Hearthkey account by an administrator. Signing in will not ask for it again until it is set up.\n\nIf this wasn't you, contact your administrator immediately.\n",
	}
}

// TestParams renders the message hearthkey-server -send-test-mail sends,
// so an operator exercises the exact path real mail takes.
type TestParams struct {
	Version string
}

// Name identifies this template for the audit log and the mail-attempts metric.
func (TestParams) Name() string { return "test" }

// Render renders the test message.
func (p TestParams) Render() Message {
	return Message{
		Subject: "Hearthkey test message",
		Text: fmt.Sprintf(
			"This message was sent by hearthkey-server %s with -send-test-mail.\n\nIf you are reading it, outbound mail is configured correctly.\n",
			p.Version),
	}
}
