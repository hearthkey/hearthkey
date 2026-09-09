package auth

import (
	"context"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// Caller is the authenticated principal behind a request, as resolved by the
// bearer middleware. Exactly one of User and Identity is set, matching
// Principal.Type. Handlers read it from the context and never look at the
// Authorization header themselves.
type Caller struct {
	Token     model.AccessToken
	Principal model.Principal
	User      *model.User
	Identity  *model.Identity
}

// IsUser reports whether the caller is a human account.
func (c Caller) IsUser() bool { return c.Principal.Type == model.PrincipalUser }

// Name is the display name for logs and the me endpoint: the user's display
// name (or email when blank), or the identity's name.
func (c Caller) Name() string {
	switch {
	case c.User != nil && c.User.DisplayName != "":
		return c.User.DisplayName
	case c.User != nil:
		return c.User.Email
	case c.Identity != nil:
		return c.Identity.Name
	}
	return ""
}

type callerKey struct{}

// WithCaller stores c in ctx.
func WithCaller(ctx context.Context, c Caller) context.Context {
	return context.WithValue(ctx, callerKey{}, c)
}

// CallerFrom returns the caller stored by WithCaller, if any.
func CallerFrom(ctx context.Context) (Caller, bool) {
	c, ok := ctx.Value(callerKey{}).(Caller)
	return c, ok
}
