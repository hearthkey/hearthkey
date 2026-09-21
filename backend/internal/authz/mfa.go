package authz

import (
	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// A project may require that the people who open it signed in with a second
// step. It is the one access question that is about the session rather than
// about the rules: it costs one comparison beside a resolution, and it is the
// reason a session records when its second step happened at all.

// ErrMfaRequiredForProject answers a member of a project that requires two-step
// verification whose session has only a password. It is asked after the
// membership is resolved — a caller who holds none is still told there is no
// such project, so a slug cannot be probed — and before anything in the
// project is read, so the refusal says why without saying what is inside.
var ErrMfaRequiredForProject = apierr.New("mfa_required_for_project", "this project requires two-step verification")

// MfaRequired reports whether a project refuses this session for want of a
// second step: the project enforces one, the caller is a person, and their
// session never took it. It is also what a listing answers with, so somebody
// who cannot open a project is told why rather than left to guess.
//
// Machine identities are exempt (design section 06, "Identities are exempt"):
// their credential is already a generated secret exchanged for a short-lived
// token, so there is no second step for one to take and requiring one would
// only make the project unreachable.
func MfaRequired(enforceMfa bool, session model.AccessToken) bool {
	return enforceMfa && session.Principal.Type == model.PrincipalUser && session.MFAAt == nil
}
