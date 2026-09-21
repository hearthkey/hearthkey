package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// PersonRefResponse is how a person appears beside something else — who holds
// a grant, who made it — to a caller who has no business with their whole
// record: a name and a photo, never an address.
type PersonRefResponse struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	PhotoURL *string `json:"photoUrl"`
	Status   string  `json:"status"`
}

func newPersonRefResponse(u model.User) PersonRefResponse {
	return PersonRefResponse{
		ID: u.ID.String(), Name: u.Name(), PhotoURL: photoURL(u.ID, u.PhotoVersion), Status: string(u.Status),
	}
}

// SubjectResponse names who something is about: a user, an identity or a
// group. A group is not a model.Principal — it is a set of them — which is why
// this is its own shape.
type SubjectResponse struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// InstancePrivilegeResponse is one grant of an instance permission: who holds
// it, what it grants, how long for, and who gave it.
type InstancePrivilegeResponse struct {
	ID      string          `json:"id"`
	Subject SubjectResponse `json:"subject"`
	// User is the holder and Group the group that is; exactly one is set.
	User  *PersonRefResponse    `json:"user"`
	Group *GroupSubjectResponse `json:"group"`
	// Permissions is the document, as it is stored.
	Permissions authz.Document `json:"permissions"`
	// The five temporary fields. They are empty on a grant that does not
	// expire, and Expired says the window has closed on one that does: the row
	// is kept and listed, marked, until someone removes it.
	IsTemporary              bool               `json:"isTemporary"`
	TemporaryMode            string             `json:"temporaryMode"`
	TemporaryRange           string             `json:"temporaryRange"`
	TemporaryAccessStartTime *httpx.Time        `json:"temporaryAccessStartTime"`
	TemporaryAccessEndTime   *httpx.Time        `json:"temporaryAccessEndTime"`
	Expired                  bool               `json:"expired"`
	CreatedBy                *PersonRefResponse `json:"createdBy"`
	CreatedAt                httpx.Time         `json:"createdAt"`
}

// InstancePrivilegeListResponse is returned by GET /instance/privileges.
type InstancePrivilegeListResponse struct {
	Privileges []InstancePrivilegeResponse `json:"privileges"`
	NextCursor *string                     `json:"nextCursor"`
}

func newInstancePrivilegeResponse(p auth.InstancePrivilege) InstancePrivilegeResponse {
	res := InstancePrivilegeResponse{
		ID: p.ID.String(), Permissions: p.Permissions,
		IsTemporary: p.IsTemporary, TemporaryMode: p.TemporaryMode, TemporaryRange: p.TemporaryRange,
		TemporaryAccessStartTime: httpx.NewTimePtr(p.TemporaryAccessStartTime),
		TemporaryAccessEndTime:   httpx.NewTimePtr(p.TemporaryAccessEndTime),
		Expired:                  p.Expired,
		CreatedAt:                httpx.NewTime(p.CreatedAt),
	}
	if p.Holder != nil {
		ref := newPersonRefResponse(*p.Holder)
		res.Subject = SubjectResponse{Type: string(model.PrincipalUser), ID: ref.ID}
		res.User = &ref
	}
	if p.Group != nil {
		ref := GroupSubjectResponse{GroupRefResponse: newGroupRefResponse(*p.Group), MemberCount: p.GroupMembers}
		res.Subject = SubjectResponse{Type: auth.HolderGroup, ID: ref.ID}
		res.Group = &ref
	}
	if p.CreatedBy != nil {
		ref := newPersonRefResponse(*p.CreatedBy)
		res.CreatedBy = &ref
	}
	return res
}

type grantInstancePrivilegeRequest struct {
	Subject subjectBody `json:"subject"`
	// Permissions is kept raw so that a rule this server will not accept
	// answers permissions_invalid naming the rule, rather than a malformed
	// body: the decoder cannot say which rule was at fault.
	Permissions json.RawMessage `json:"permissions"`
	// TemporaryRange limits the grant to that long from now; empty is forever.
	TemporaryRange string `json:"temporaryRange"`
}

type subjectBody struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

func (s *Server) listInstancePrivileges(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePage(r)
	if err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	q := r.URL.Query()
	list, next, err := s.users.InstancePrivileges(r.Context(),
		auth.PrivilegeQuery{Type: q.Get("type"), SubjectID: q.Get("subjectId")}, page)
	if s.privilegeError(w, r, err) {
		return
	}
	res := InstancePrivilegeListResponse{
		Privileges: make([]InstancePrivilegeResponse, 0, len(list)), NextCursor: httpx.Cursor(next),
	}
	for _, p := range list {
		res.Privileges = append(res.Privileges, newInstancePrivilegeResponse(p))
	}
	httpx.JSON(w, http.StatusOK, res)
}

func (s *Server) grantInstancePrivilege(w http.ResponseWriter, r *http.Request) {
	var req grantInstancePrivilegeRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Fail(w, http.StatusBadRequest, err)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	granted, err := s.users.GrantInstancePrivilege(r.Context(), c, auth.GrantInput{
		SubjectType: req.Subject.Type, SubjectID: req.Subject.ID,
		Permissions: req.Permissions, TemporaryRange: req.TemporaryRange,
	})
	if s.privilegeError(w, r, err) {
		return
	}
	httpx.JSON(w, http.StatusCreated, newInstancePrivilegeResponse(granted))
}

func (s *Server) revokeInstancePrivilege(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		// An id that is not a UUID is the same answer as a grant that is not
		// there, as it is everywhere else.
		httpx.Fail(w, http.StatusNotFound, auth.ErrInstancePrivilegeNotFound)
		return
	}
	c, _ := auth.CallerFrom(r.Context())
	if s.privilegeError(w, r, s.users.RevokeInstancePrivilege(r.Context(), c, id)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// privilegeError writes the response for an instance privilege error and
// reports whether it did. Everything it does not name is a lifecycle error,
// answered as the people routes answer it.
func (s *Server) privilegeError(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, auth.ErrInstancePrivilegeNotFound):
		httpx.Fail(w, http.StatusNotFound, err)
	case errors.Is(err, authz.ErrPermissionsInvalid), errors.Is(err, model.ErrTemporaryRangeInvalid):
		httpx.Fail(w, http.StatusBadRequest, err)
	default:
		return s.userError(w, r, err)
	}
	return true
}
