// Package api holds the shapes the HTTP API speaks: every request body a
// handler decodes and every response it writes, with the functions that build
// a response from what a service returned. Handlers, routing and
// authorisation stay in internal/server; nothing here reads a request or
// decides who may see what, so a type can be found by the route's area
// without reading a handler.
//
// Names follow one scheme. A body a handler decodes is an XRequest and one it
// writes is an XResponse; the small shapes that name another object inside
// either direction — UserRef, GroupRef, GroupSubject, IdentityRef,
// OrganizationRef and Subject — are refs and carry no suffix. A builder is New followed by the
// name of what it returns, so NewMembershipResponse builds a
// MembershipResponse and NewGroupRefs a []GroupRef.
//
// A list route answers {"<plural>": [...]} beside the page fields, which it
// gets by embedding httpx.PageInfo with no tag so that they flatten into the
// same object. The temporary fields of a grant are embedded the same way, as
// TemporaryWindowResponse and TemporaryWindowRequest, so every grant spells
// them alike.
package api

import (
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/model"
)

// UserRef is how a user appears beside something else — who holds a
// grant, who made it — to a caller who has no business with their whole
// record: a name, an address and a photo.
type UserRef struct {
	ID       string  `json:"id"`
	Email    string  `json:"email"`
	Name     string  `json:"name"`
	PhotoURL *string `json:"photoUrl"`
	Status   string  `json:"status"`
}

// NewUserRef names a user.
func NewUserRef(u model.User) UserRef {
	return UserRef{
		ID: u.ID.String(), Email: u.Email, Name: u.Name(), PhotoURL: photoURL(u.ID, u.PhotoVersion), Status: string(u.Status),
	}
}

// OrganizationRef names the organization that owns something: a project, a
// user, an identity, a group.
type OrganizationRef struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// NewOrganizationRef names an organization, or answers nil for something that
// is instance-level.
func NewOrganizationRef(o *model.OrganizationRef) *OrganizationRef {
	if o == nil {
		return nil
	}
	return &OrganizationRef{ID: o.ID.String(), Slug: o.Slug, Name: o.Name}
}

// GroupRef names a group: one a person belongs to, or one that is the subject
// of something else.
type GroupRef struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// NewGroupRef names a group.
func NewGroupRef(g model.Group) GroupRef {
	return GroupRef{ID: g.ID.String(), Slug: g.Slug, Name: g.Name}
}

// NewGroupRefs names a person's groups, in the order the store read them.
func NewGroupRefs(groups []model.Group) []GroupRef {
	out := make([]GroupRef, 0, len(groups))
	for _, g := range groups {
		out = append(out, NewGroupRef(g))
	}
	return out
}

// GroupSubject is a group named as the subject of something else — a project
// membership, an instance grant — with how many principals it holds, so a
// client can say "the 5 people in platform" without a second request.
type GroupSubject struct {
	GroupRef
	MemberCount int `json:"memberCount"`
}

// NewGroupSubject names a group that is the subject of something, with the
// number of principals in it.
func NewGroupSubject(g model.Group, members int) GroupSubject {
	return GroupSubject{GroupRef: NewGroupRef(g), MemberCount: members}
}

// IdentityRef names a machine identity.
type IdentityRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// NewIdentityRef names a machine identity.
func NewIdentityRef(i model.Identity) IdentityRef {
	return IdentityRef{ID: i.ID.String(), Name: i.Name}
}

// Subject names who something is about: a user, an identity or a group. A
// group is not a model.Principal — it is a set of them — which is why this is
// its own shape. It is the same in both directions: a request names the
// principal it adds with it and a response says whom a row is about.
type Subject struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// TemporaryWindowResponse is the five temporary fields of a grant — a role
// assignment, an additional privilege, an instance privilege — and whether
// its window has closed. They are empty on a grant that does not expire; an
// expired one is kept and listed, marked, until somebody removes it. It is
// embedded with no tag, so its fields sit in the grant's own object.
type TemporaryWindowResponse struct {
	IsTemporary              bool        `json:"isTemporary"`
	TemporaryMode            string      `json:"temporaryMode"`
	TemporaryRange           string      `json:"temporaryRange"`
	TemporaryAccessStartTime *httpx.Time `json:"temporaryAccessStartTime"`
	TemporaryAccessEndTime   *httpx.Time `json:"temporaryAccessEndTime"`
	Expired                  bool        `json:"expired"`
}

// NewTemporaryWindowResponse renders a grant's window, nil for one that does
// not expire, and whether it has closed, which the service decided against
// its own clock.
func NewTemporaryWindowResponse(w *model.TemporaryWindow, expired bool) TemporaryWindowResponse {
	if w == nil {
		return TemporaryWindowResponse{Expired: expired}
	}
	return TemporaryWindowResponse{
		IsTemporary: true, TemporaryMode: w.Mode, TemporaryRange: w.Range,
		TemporaryAccessStartTime: httpx.NewTimePtr(&w.Start),
		TemporaryAccessEndTime:   httpx.NewTimePtr(&w.End),
		Expired:                  expired,
	}
}

// TemporaryWindowRequest is the temporary fields a request may set on a role
// assignment or an additional privilege. Each is a pointer because a patch
// tells a field it leaves alone from one it clears; a create reads an absent
// field as its zero value.
type TemporaryWindowRequest struct {
	IsTemporary    *bool   `json:"isTemporary"`
	TemporaryMode  *string `json:"temporaryMode"`
	TemporaryRange *string `json:"temporaryRange"`
}
