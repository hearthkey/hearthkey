package api

import (
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/license"
)

// FeaturesResponse is every licensed feature's named check, answered. A
// client shows what is true and never asks about a tier.
type FeaturesResponse struct {
	Organizations bool `json:"organizations"`
}

// NewFeaturesResponse renders the named checks.
func NewFeaturesResponse(f license.FeatureSet) FeaturesResponse {
	return FeaturesResponse{Organizations: f.Organizations}
}

// LicenseRequest is the body of PUT /instance/license.
type LicenseRequest struct {
	Key string `json:"key"`
}

// LicenseResponse is the instance's licence as GET, PUT and POST
// /instance/license answer it. It never carries the key.
type LicenseResponse struct {
	// State is community, licensed, grace or lapsed.
	State string `json:"state"`
	// Licensed says a licence is in force: licensed or grace.
	Licensed bool             `json:"licensed"`
	Features FeaturesResponse `json:"features"`
	// KeyFromEnvironment says HEARTHKEY_LICENSE_KEY set the key, so it can be
	// neither replaced nor removed here.
	KeyFromEnvironment bool `json:"keyFromEnvironment"`
	// LicenseID and the times below come from the lease in force, and are
	// null when no lease verifies.
	LicenseID          *string     `json:"licenseId"`
	SubscriptionEndsAt *httpx.Time `json:"subscriptionEndsAt"`
	LeaseIssuedAt      *httpx.Time `json:"leaseIssuedAt"`
	LeaseValidUntil    *httpx.Time `json:"leaseValidUntil"`
	// RevokedAt is when the licence service said the licence was revoked.
	RevokedAt *httpx.Time `json:"revokedAt"`
	// GraceEndsAt is when the instance lapses, in the grace state only.
	GraceEndsAt *httpx.Time `json:"graceEndsAt"`
	// LastCheckIn is null before the first one.
	LastCheckIn *LicenseCheckInResponse `json:"lastCheckIn"`
}

// LicenseCheckInResponse is the last check-in: when, how it ended, and the
// counts it sent, which are everything it sent beside the key, the instance
// id and the server version.
type LicenseCheckInResponse struct {
	At      httpx.Time            `json:"at"`
	Outcome string                `json:"outcome"`
	Counts  LicenseCountsResponse `json:"counts"`
}

// LicenseCountsResponse is the three counts a check-in reports.
type LicenseCountsResponse struct {
	Organizations int `json:"organizations"`
	ActivePeople  int `json:"activePeople"`
	Identities    int `json:"identities"`
}

// NewLicenseResponse renders the licence.
func NewLicenseResponse(s license.Status) LicenseResponse {
	res := LicenseResponse{
		State:              string(s.State),
		Licensed:           s.State.InForce(),
		Features:           NewFeaturesResponse(s.Features),
		KeyFromEnvironment: s.KeyFromEnvironment,
		SubscriptionEndsAt: httpx.NewTimePtr(s.SubscriptionEndsAt),
		LeaseIssuedAt:      httpx.NewTimePtr(s.LeaseIssuedAt),
		LeaseValidUntil:    httpx.NewTimePtr(s.LeaseValidUntil),
		RevokedAt:          httpx.NewTimePtr(s.RevokedAt),
		GraceEndsAt:        httpx.NewTimePtr(s.GraceEndsAt),
	}
	if s.LicenseID != "" {
		id := s.LicenseID
		res.LicenseID = &id
	}
	if c := s.LastCheckIn; c != nil {
		res.LastCheckIn = &LicenseCheckInResponse{
			At: httpx.NewTime(c.At), Outcome: string(c.Outcome),
			Counts: LicenseCountsResponse{Organizations: c.Counts.Organizations, ActivePeople: c.Counts.ActivePeople, Identities: c.Counts.Identities},
		}
	}
	return res
}
