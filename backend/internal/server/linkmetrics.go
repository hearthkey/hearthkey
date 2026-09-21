package server

import (
	"errors"

	"github.com/hearthkey/hearthkey-backend/internal/auth"
)

// LinkMetrics counts what becomes of the single-use links this server issues:
// invitations and password resets, each by outcome. internal/metrics
// implements it; a server built without metrics counts nothing. The outcome is
// a fixed enumeration and carries no person, address or token, so the counters
// say how the two flows are going without saying whose they were.
type LinkMetrics interface {
	RecordInvitation(outcome string)
	RecordResetLink(outcome string)
}

// The outcomes, which are the whole vocabulary of both counters.
const (
	// linkIssued is an administrator making a link, linkResent one of them
	// replacing an invitation that has not been taken up.
	linkIssued = "issued"
	linkResent = "resent"
	// linkRequested is somebody asking for a reset themselves. It says
	// nothing about whether an account matched, because the route does not
	// know either: that is the whole point of it.
	linkRequested = "requested"
	// linkAccepted and linkUsed are a link spent: an invitation turned into
	// an account, a reset turned into a new password.
	linkAccepted = "accepted"
	linkUsed     = "used"
	// linkInvalid is a link that would not resolve — used, superseded,
	// expired or never valid — which is one code and never says which.
	linkInvalid = "invalid"
)

// recordInvitation counts one thing that happened to an invitation link.
func (s *Server) recordInvitation(outcome string) {
	if s.metrics == nil {
		return
	}
	s.metrics.RecordInvitation(outcome)
}

// recordResetLink counts one thing that happened to a password reset link.
func (s *Server) recordResetLink(outcome string) {
	if s.metrics == nil {
		return
	}
	s.metrics.RecordResetLink(outcome)
}

// countInvitationSpent counts a route that resolved an invitation: spent when
// it worked, invalid when the link would not resolve. Any other failure is
// about the request rather than the link and is counted as neither. An empty
// spent means the route does not spend the link, so only the refusal counts;
// describing one is not using it.
func (s *Server) countInvitationSpent(spent string, err error) {
	switch {
	case err == nil && spent != "":
		s.recordInvitation(spent)
	case err != nil && errors.Is(err, auth.ErrInvitationInvalid):
		s.recordInvitation(linkInvalid)
	}
}

// countResetSpent is countInvitationSpent for a password reset link.
func (s *Server) countResetSpent(err error) {
	switch {
	case err == nil:
		s.recordResetLink(linkUsed)
	case errors.Is(err, auth.ErrResetTokenInvalid):
		s.recordResetLink(linkInvalid)
	}
}
