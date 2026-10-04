package server

import (
	"errors"
	"net/http"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/auth"
	"github.com/hearthkey/hearthkey/backend/internal/authz"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/license"
)

// The instance's licence page. Every route is an instance administrator's,
// and answers what the license.Manager the server was built with says; in a
// build with nothing wired in that is the community answer.

// subjectLicense is what a refusal on these routes names. Like settings it is
// a label for a client to word, not a permission-document subject.
const subjectLicense = authz.Subject("license")

// licenseActor is who a licence change is recorded as.
func licenseActor(c auth.Caller) license.Actor {
	return license.Actor{Principal: c.Principal, Name: c.Name()}
}

func (s *Server) getLicense(w http.ResponseWriter, r *http.Request) {
	st, err := s.license.Status(r.Context())
	if s.licenseError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewLicenseResponse(st))
}

// putLicense takes a key and checks it in at once; it is kept only when the
// licence service answers with a lease that verifies.
func (s *Server) putLicense(w http.ResponseWriter, r *http.Request) {
	var req api.LicenseRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	st, err := s.license.Install(r.Context(), licenseActor(c), req.Key)
	if s.licenseError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewLicenseResponse(st))
}

func (s *Server) deleteLicense(w http.ResponseWriter, r *http.Request) {
	c, _ := auth.CallerFrom(r.Context())
	if _, err := s.license.Remove(r.Context(), licenseActor(c)); s.licenseError(w, r, err) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// checkInLicense checks the held key in now, which is what the licence page
// offers after a failed scheduled one.
func (s *Server) checkInLicense(w http.ResponseWriter, r *http.Request) {
	c, _ := auth.CallerFrom(r.Context())
	st, err := s.license.CheckIn(r.Context(), licenseActor(c))
	if s.licenseError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusOK, api.NewLicenseResponse(st))
}

// licenseError writes the response for a licence error and reports whether
// it did.
func (s *Server) licenseError(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, license.ErrInvalid):
		httpx.Fail(w, http.StatusBadRequest, err)
	case errors.Is(err, license.ErrBoundElsewhere), errors.Is(err, license.ErrReadOnly):
		httpx.Fail(w, http.StatusConflict, err)
	case errors.Is(err, license.ErrRequired):
		httpx.Fail(w, http.StatusForbidden, err)
	case errors.Is(err, license.ErrServiceUnreachable):
		httpx.Fail(w, http.StatusBadGateway, err)
	default:
		s.internalError(w, r, err)
	}
	return true
}
