package organizations

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/internal/audit"
	"github.com/hearthkey/hearthkey-backend/internal/auth"
	"github.com/hearthkey/hearthkey-backend/internal/authz"
	"github.com/hearthkey/hearthkey-backend/internal/httpx"
	"github.com/hearthkey/hearthkey-backend/internal/model"
	"github.com/hearthkey/hearthkey-backend/internal/organizations"
	"github.com/hearthkey/hearthkey-backend/internal/store"
)

// A guardrail is part of an organization's policy: a named forbid-only rule
// list that binds every principal of one kind in every project the
// organization owns. Reading guardrails needs policy: read and changing them
// policy: edit, as the rest of the policy does. Writing or editing one, a
// loosening included, needs a licence that lets organizations grow, for the
// reason editing the rest of the policy does; deleting one never asks, so a
// lapsed organization can still take one away. Resolution reads them from the
// store on every request; nothing here is consulted at the door.

// Guardrail is a guardrail as the routes serve it: the row, its document read,
// and who created it.
type Guardrail struct {
	model.Guardrail
	Permissions authz.Document
	CreatedBy   *model.User
}

// GuardrailInput is what a create or a patch of a guardrail names; a nil
// field is absent. On create the slug, appliesTo and permissions are needed
// and the name defaults to the slug.
type GuardrailInput struct {
	Slug        *string
	Name        *string
	Description *string
	AppliesTo   *string
	Permissions json.RawMessage
}

// Guardrails lists one page of an organization's guardrails in slug order.
func (s *Service) Guardrails(ctx context.Context, a Access, search string, page httpx.Page) (httpx.Listing[Guardrail], error) {
	if err := a.Standing.Require(authz.SubjectPolicy, authz.ActionRead); err != nil {
		return httpx.Listing[Guardrail]{}, err
	}
	got, err := s.st.ListGuardrails(ctx, a.Organization.ID, search, store.PageAt(page.After, page.Limit))
	if err != nil {
		return httpx.Listing[Guardrail]{}, fmt.Errorf("list guardrails: %w", err)
	}
	l := httpx.PageOf(got.Rows, got.Total, got.Offset, got.Before, page, store.GuardrailCursorKey)
	list, err := s.guardrails(ctx, l.Rows)
	if err != nil {
		return httpx.Listing[Guardrail]{}, err
	}
	return httpx.ListingOf(l, list), nil
}

// Guardrail reads one guardrail by slug.
func (s *Service) Guardrail(ctx context.Context, a Access, slug string) (Guardrail, error) {
	if err := a.Standing.Require(authz.SubjectPolicy, authz.ActionRead); err != nil {
		return Guardrail{}, err
	}
	row, err := s.st.GetGuardrail(ctx, a.Organization.ID, slug)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Guardrail{}, organizations.ErrGuardrailNotFound
	case err != nil:
		return Guardrail{}, fmt.Errorf("get guardrail: %w", err)
	}
	return s.guardrail(ctx, row)
}

// CreateGuardrail writes a guardrail, for a caller holding policy: edit there,
// while the licence lets organizations grow. Every rule must forbid.
func (s *Service) CreateGuardrail(ctx context.Context, c auth.Caller, a Access, in GuardrailInput) (Guardrail, error) {
	if err := a.Standing.Require(authz.SubjectPolicy, authz.ActionEdit); err != nil {
		return Guardrail{}, err
	}
	if !s.lic.OrganizationsEnabled() {
		return Guardrail{}, organizations.LicenseRequired()
	}
	if in.Slug == nil {
		return Guardrail{}, model.ErrSlugInvalid
	}
	if in.AppliesTo == nil {
		return Guardrail{}, auth.ErrSettingInvalid.With(map[string]any{"setting": "appliesTo"})
	}
	if in.Permissions == nil {
		return Guardrail{}, auth.ErrSettingInvalid.With(map[string]any{"setting": "permissions"})
	}
	if in.Name == nil {
		in.Name = in.Slug
	}
	patch, err := guardrailPatch(in)
	if err != nil {
		return Guardrail{}, err
	}
	description := ""
	if patch.Description != nil {
		description = *patch.Description
	}
	creator := c.Principal.ID
	var createdBy *uuid.UUID
	if c.User != nil {
		createdBy = &creator
	}
	row, err := s.st.CreateGuardrail(ctx, store.NewGuardrail{
		OrganizationID: a.Organization.ID, Slug: *patch.Slug, Name: *patch.Name, Description: description,
		AppliesTo: *patch.AppliesTo, Permissions: patch.Permissions, CreatedBy: createdBy,
	})
	switch {
	case errors.Is(err, store.ErrConflict):
		return Guardrail{}, organizations.ErrGuardrailSlugTaken
	case err != nil:
		return Guardrail{}, fmt.Errorf("create guardrail: %w", err)
	}
	s.recordGuardrail(ctx, c, audit.GuardrailCreated, a.Organization.ID, row.Slug, nil, row.Permissions)
	return s.guardrail(ctx, row)
}

// UpdateGuardrail changes a guardrail, for a caller holding policy: edit
// there, while the licence lets organizations grow: loosening one is still
// editing the policy, and an organization that may not change its policy
// takes a guardrail away by deleting it.
func (s *Service) UpdateGuardrail(ctx context.Context, c auth.Caller, a Access, slug string, in GuardrailInput) (Guardrail, error) {
	if err := a.Standing.Require(authz.SubjectPolicy, authz.ActionEdit); err != nil {
		return Guardrail{}, err
	}
	if !s.lic.OrganizationsEnabled() {
		return Guardrail{}, organizations.LicenseRequired()
	}
	before, err := s.st.GetGuardrail(ctx, a.Organization.ID, slug)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Guardrail{}, organizations.ErrGuardrailNotFound
	case err != nil:
		return Guardrail{}, fmt.Errorf("get guardrail: %w", err)
	}
	patch, err := guardrailPatch(in)
	if err != nil {
		return Guardrail{}, err
	}
	row, err := s.st.UpdateGuardrail(ctx, a.Organization.ID, slug, patch)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return Guardrail{}, organizations.ErrGuardrailNotFound
	case errors.Is(err, store.ErrConflict):
		return Guardrail{}, organizations.ErrGuardrailSlugTaken
	case err != nil:
		return Guardrail{}, fmt.Errorf("update guardrail: %w", err)
	}
	s.recordGuardrail(ctx, c, audit.GuardrailUpdated, a.Organization.ID, row.Slug, before.Permissions, row.Permissions)
	return s.guardrail(ctx, row)
}

// DeleteGuardrail removes a guardrail, for a caller holding policy: edit
// there. It takes a restriction away and is never refused by the licence.
func (s *Service) DeleteGuardrail(ctx context.Context, c auth.Caller, a Access, slug string) error {
	if err := a.Standing.Require(authz.SubjectPolicy, authz.ActionEdit); err != nil {
		return err
	}
	row, err := s.st.DeleteGuardrail(ctx, a.Organization.ID, slug)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return organizations.ErrGuardrailNotFound
	case err != nil:
		return fmt.Errorf("delete guardrail: %w", err)
	}
	s.recordGuardrail(ctx, c, audit.GuardrailDeleted, a.Organization.ID, row.Slug, row.Permissions, nil)
	return nil
}

// guardrailPatch checks every field a request names and turns it into what the
// store writes. The document is read in the project grammar and every rule
// must forbid, which internal/authz decides.
func guardrailPatch(in GuardrailInput) (store.GuardrailPatch, error) {
	var out store.GuardrailPatch
	if in.Slug != nil {
		if err := model.ValidateSlug(*in.Slug); err != nil {
			return store.GuardrailPatch{}, err
		}
		out.Slug = in.Slug
	}
	if in.Name != nil {
		name, err := model.NormalizeName(*in.Name)
		if err != nil {
			return store.GuardrailPatch{}, err
		}
		out.Name = &name
	}
	if in.Description != nil {
		description, err := model.NormalizeDescription(*in.Description)
		if err != nil {
			return store.GuardrailPatch{}, err
		}
		out.Description = &description
	}
	if in.AppliesTo != nil {
		kind := model.GuardrailAppliesTo(*in.AppliesTo)
		if !kind.Valid() {
			return store.GuardrailPatch{}, auth.ErrSettingInvalid.With(map[string]any{"setting": "appliesTo"})
		}
		out.AppliesTo = &kind
	}
	if in.Permissions != nil {
		document := authz.Document{}
		if err := json.Unmarshal(in.Permissions, &document); err != nil {
			return store.GuardrailPatch{}, err
		}
		if err := authz.ValidateGuardrailDocument(document); err != nil {
			return store.GuardrailPatch{}, err
		}
		raw, err := json.Marshal(document)
		if err != nil {
			return store.GuardrailPatch{}, fmt.Errorf("write permissions: %w", err)
		}
		out.Permissions = raw
	}
	return out, nil
}

// guardrail is one row as the routes serve it.
func (s *Service) guardrail(ctx context.Context, row model.Guardrail) (Guardrail, error) {
	list, err := s.guardrails(ctx, []model.Guardrail{row})
	if err != nil {
		return Guardrail{}, err
	}
	return list[0], nil
}

// guardrails reads each row's document and names who made it, one query for
// the people of the whole page. A stored document was validated on the way
// in, so one that will not read is a broken row.
func (s *Service) guardrails(ctx context.Context, rows []model.Guardrail) ([]Guardrail, error) {
	var people []uuid.UUID
	for _, g := range rows {
		if g.CreatedBy != nil {
			people = append(people, *g.CreatedBy)
		}
	}
	users, err := s.st.GetUsersByID(ctx, people)
	if err != nil {
		return nil, fmt.Errorf("get users: %w", err)
	}
	byID := make(map[uuid.UUID]model.User, len(users))
	for _, u := range users {
		byID[u.ID] = u
	}
	out := make([]Guardrail, 0, len(rows))
	for _, g := range rows {
		item := Guardrail{Guardrail: g}
		if err := json.Unmarshal(g.Permissions, &item.Permissions); err != nil {
			return nil, fmt.Errorf("read guardrail permissions: %w", err)
		}
		if g.CreatedBy != nil {
			if u, ok := byID[*g.CreatedBy]; ok {
				item.CreatedBy = &u
			}
		}
		out = append(out, item)
	}
	return out, nil
}

// recordGuardrail reports a change to a guardrail: who, which one, and a short
// hash of the document before and after rather than the rules themselves.
func (s *Service) recordGuardrail(ctx context.Context, c auth.Caller, action string, org uuid.UUID, slug string, before, after []byte) {
	s.record(ctx, c, action, org, func(e *audit.Event) {
		e.Role, e.DocumentBefore, e.DocumentAfter = slug, documentHash(before), documentHash(after)
	})
}

// documentHash is the first eight hex characters of a document's SHA-256,
// enough to tell two versions apart and carrying none of the rules. An absent
// document has none.
func documentHash(doc []byte) string {
	if doc == nil {
		return ""
	}
	sum := sha256.Sum256(doc)
	return hex.EncodeToString(sum[:4])
}
