package server

import (
	"errors"
	"net/http"

	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/model"
	"github.com/hearthkey/hearthkey/backend/internal/organizations"
	"github.com/hearthkey/hearthkey/backend/internal/store"
)

// A user, an identity or a group is instance-level or owned by one
// organization. The listings of each take ?organization= to narrow to one
// owner: an organization's id or slug, or "none" for the instance-level ones.

// ownerFilter reads ?organization=. An organization that is not there, or
// is deleted, is organization_not_found; the answer is written here when it
// is a refusal.
func (s *Server) ownerFilter(w http.ResponseWriter, r *http.Request) (store.OwnerFilter, bool) {
	ref := r.URL.Query().Get("organization")
	switch ref {
	case "":
		return store.OwnerFilter{}, true
	case "none":
		return store.InstanceLevel(), true
	}
	org, err := s.liveOrganization(r, ref)
	if err != nil {
		if errors.Is(err, organizations.ErrNotFound) {
			httpx.Fail(w, http.StatusNotFound, err)
		} else {
			s.internalError(w, r, err)
		}
		return store.OwnerFilter{}, false
	}
	return store.OwnedBy(org.ID), true
}

// liveOrganization looks a live organization up by id or slug, answering
// organization_not_found for anything else.
func (s *Server) liveOrganization(r *http.Request, ref string) (model.Organization, error) {
	return s.projects.Organization(r.Context(), ref)
}
