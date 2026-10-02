package license

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/license"
)

// DefaultServiceURL is the licence service a check-in goes to unless
// HEARTHKEY_LICENSE_SERVICE_URL says otherwise. It is a placeholder until the
// service has an address: the .invalid domain never resolves, so a check-in
// against it ends unreachable rather than reaching somebody else.
const DefaultServiceURL = "https://license.hearthkey.invalid"

// CheckInPath is appended to the service URL.
const CheckInPath = "/v1/check-in"

// requestTimeout bounds one check-in, connection and answer together.
const requestTimeout = 30 * time.Second

// maxAnswer bounds how much of an answer is read.
const maxAnswer = 1 << 20

// CheckInRequest is the whole of what a check-in sends. Its fields and their
// names are the contract with the licence service and are published in the
// README word for word; adding one is a change to both.
type CheckInRequest struct {
	LicenseKey    string        `json:"licenseKey"`
	InstanceID    uuid.UUID     `json:"instanceId"`
	ServerVersion string        `json:"serverVersion"`
	Counts        CheckInCounts `json:"counts"`
}

// CheckInCounts are the three counts a check-in reports.
type CheckInCounts struct {
	Organizations int `json:"organizations"`
	ActivePeople  int `json:"activePeople"`
	Identities    int `json:"identities"`
}

// CheckInAnswer is what the service answers a check-in it accepts with.
type CheckInAnswer struct {
	Lease SignedLease `json:"lease"`
}

// ErrorAnswer is what the service answers a check-in it refuses with.
type ErrorAnswer struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// The codes the service refuses a check-in with.
const (
	codeInvalid        = "license_invalid"
	codeBoundElsewhere = "license_bound_elsewhere"
	codeRevoked        = "license_revoked"
)

// exchange is one check-in: the request out, the answer read, the lease
// verified. It never returns the key in an error.
type exchange struct {
	outcome license.Outcome
	lease   *Lease
	signed  SignedLease
	// detail says why a check-in that got no lease ended as it did, for the
	// log; it never reaches a client.
	detail string
}

func (c *Client) exchange(ctx context.Context, key string, instance uuid.UUID, counts license.Counts) exchange {
	body, err := json.Marshal(CheckInRequest{
		LicenseKey: key, InstanceID: instance, ServerVersion: c.opts.ServerVersion,
		Counts: CheckInCounts{Organizations: counts.Organizations, ActivePeople: counts.ActivePeople, Identities: counts.Identities},
	})
	if err != nil {
		return exchange{outcome: license.OutcomeUnreachable, detail: "encode request: " + err.Error()}
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.serviceURL+CheckInPath, bytes.NewReader(body))
	if err != nil {
		return exchange{outcome: license.OutcomeUnreachable, detail: "build request: " + err.Error()}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "hearthkey-server/"+c.opts.ServerVersion)
	res, err := c.http.Do(req)
	if err != nil {
		return exchange{outcome: license.OutcomeUnreachable, detail: "request: " + scrub(err.Error(), key)}
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return exchange{outcome: license.OutcomeUnreachable, detail: "read answer: " + err.Error()}
	}

	if res.StatusCode == http.StatusOK {
		var a CheckInAnswer
		if err := json.Unmarshal(raw, &a); err != nil {
			return exchange{outcome: license.OutcomeUnreachable, detail: "answer is not a lease: " + err.Error()}
		}
		l, err := Verify(a.Lease, c.trusted, instance)
		if err != nil {
			return exchange{outcome: license.OutcomeLeaseRefused, detail: err.Error()}
		}
		return exchange{outcome: license.OutcomeOK, lease: &l, signed: a.Lease}
	}

	var e ErrorAnswer
	_ = json.Unmarshal(raw, &e)
	detail := fmt.Sprintf("status %d code %q", res.StatusCode, e.Error.Code)
	switch e.Error.Code {
	case codeInvalid:
		return exchange{outcome: license.OutcomeInvalid, detail: detail}
	case codeBoundElsewhere:
		return exchange{outcome: license.OutcomeBoundElsewhere, detail: detail}
	case codeRevoked:
		return exchange{outcome: license.OutcomeRevoked, detail: detail}
	default:
		return exchange{outcome: license.OutcomeUnreachable, detail: detail}
	}
}

// errFor is what a refused install or an on-demand check-in answers. A
// revoked licence is not an error of the check-in — the grace period it
// starts is the answer — except when installing, where a revoked key is one
// the service does not accept.
func errFor(o license.Outcome, installing bool) error {
	switch o {
	case license.OutcomeOK:
		return nil
	case license.OutcomeInvalid:
		return license.ErrInvalid
	case license.OutcomeBoundElsewhere:
		return license.ErrBoundElsewhere
	case license.OutcomeRevoked:
		if installing {
			return license.ErrInvalid
		}
		return nil
	default:
		return license.ErrServiceUnreachable
	}
}

// scrub removes the key from a transport error, in case a URL or a body ever
// carries it into one.
func scrub(msg, key string) string {
	if key == "" {
		return msg
	}
	return string(bytes.ReplaceAll([]byte(msg), []byte(key), []byte("[key]")))
}

// newHTTPClient is the client a check-in goes through: the default transport,
// with the proxy taken from HTTPS_PROXY and NO_PROXY as Go reads them.
func newHTTPClient() *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = http.ProxyFromEnvironment
	return &http.Client{Transport: t, Timeout: requestTimeout}
}
