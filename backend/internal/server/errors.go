package server

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// MaxExportPrefixes bounds the prefix list of one export. Each prefix is one
// LIKE predicate in the query, so the list is kept small; the CLI sends one
// per --prefix flag.
const MaxExportPrefixes = 32

// The failures the HTTP layer names itself, because no domain package knows
// about them or because the same code answers for more than one of them.
// Every other code belongs to the package that raises it; README.md has the
// whole table and a test keeps the two in step.
var (
	errPathInvalid          = apierr.New("path_invalid", "the path is not valid percent-encoding")
	errValueRequired        = apierr.New("value_required", "value is required")
	errNothingToChange      = apierr.New("nothing_to_change", "nothing to change: give name and/or allowPatterns")
	errCurrentPasswordWrong = apierr.New("current_password_incorrect", "current password is incorrect")
	errCrossSiteRequest     = apierr.New("cross_site_request", "cross-site request rejected")
	errLoginRequestNotFound = apierr.New("login_request_not_found", "no such login request")
	errLoginRequestExpired  = apierr.New("login_request_expired", "the login request has expired")
	errRouteNotFound        = apierr.New("route_not_found", "no such route")
	errMethodNotAllowed     = apierr.New("method_not_allowed", "method not allowed")
	errVersionsReadOnly     = apierr.New("versions_read_only", "versions are read-only")
	errTooManyPrefixes      = apierr.New("too_many_prefixes", fmt.Sprintf("at most %d prefixes per export", MaxExportPrefixes)).With(map[string]any{"max": MaxExportPrefixes})
	errPrefixTooLong        = apierr.New("prefix_too_long", fmt.Sprintf("a prefix must be at most %d characters", model.MaxKeyLength)).With(map[string]any{"max": model.MaxKeyLength})
	errRateLimited          = apierr.New("rate_limited", "too many attempts; retry later")
	errUnavailable          = apierr.New("unavailable", "the server is temporarily unavailable")
)

// unavailable answers a route whose dependency is missing: "database" or
// "keys".
func unavailable(w http.ResponseWriter, reason string) {
	httpx.Fail(w, http.StatusServiceUnavailable, errUnavailable.With(map[string]any{"reason": reason}))
}

// rateLimited answers a throttled caller with the wait in whole seconds, in
// the Retry-After header and in params alike.
func rateLimited(w http.ResponseWriter, seconds int) {
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	httpx.Fail(w, http.StatusTooManyRequests, errRateLimited.With(map[string]any{"retryAfter": seconds}))
}

// retryAfterSeconds rounds a wait up to the next whole second.
func retryAfterSeconds(d time.Duration) int { return int(d.Round(time.Second)/time.Second) + 1 }
