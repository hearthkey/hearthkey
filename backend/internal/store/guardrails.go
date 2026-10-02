package store

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hearthkey/hearthkey-backend/internal/model"
)

// A guardrail is an organization's forbid-only rule list, bound to every
// principal of one kind in every project the organization owns. The rows are
// read and written here; whether every rule forbids is internal/authz's, asked
// before a document is handed over, and the document is jsonb on the way in
// and bytes on the way out, as a role's is. Resolution reads them in the same
// query as everything else a principal holds in a project (ProjectStanding),
// so a guardrail written or removed lands on the next request.

const guardrailColumns = "gr.id, gr.organization_id, gr.slug, gr.name, gr.description, gr.applies_to, gr.permissions, " +
	"gr.created_by, gr.created_at, gr.updated_at"

var scanGuardrail = pgx.RowToStructByName[model.Guardrail]

// NewGuardrail is a guardrail to write.
type NewGuardrail struct {
	OrganizationID uuid.UUID
	Slug           string
	Name           string
	Description    string
	AppliesTo      model.GuardrailAppliesTo
	Permissions    []byte
	CreatedBy      *uuid.UUID
}

// GuardrailPatch changes a guardrail; a nil field is left alone.
type GuardrailPatch struct {
	Slug        *string
	Name        *string
	Description *string
	AppliesTo   *model.GuardrailAppliesTo
	Permissions []byte
}

// GuardrailCursorKey is the sort key a guardrail listing pages on: the slug,
// unique within the organization.
func GuardrailCursorKey(g model.Guardrail) string { return g.Slug }

// ListGuardrails returns one page of an organization's guardrails in slug
// order whose name or slug contains search, and how many that is.
func (s *Store) ListGuardrails(ctx context.Context, orgID uuid.UUID, search string, page PageQuery) (Paged[model.Guardrail], error) {
	l := newListing("organization_guardrails gr", orgID)
	l.where("gr.organization_id = $1", searchAny(search, &l.args, "gr.name", "gr.slug"))
	var after cursorCond
	if page.After != "" {
		after = afterOne("gr.slug", page.After)
	}
	return listPage(ctx, s, l, columns(guardrailColumns), "gr.slug", after, page, scanGuardrail)
}

// GetGuardrail reads one of an organization's guardrails by slug.
func (s *Store) GetGuardrail(ctx context.Context, orgID uuid.UUID, slug string) (model.Guardrail, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT "+guardrailColumns+" FROM organization_guardrails gr WHERE gr.organization_id = $1 AND gr.slug = $2", orgID, slug)
	if err != nil {
		return model.Guardrail{}, wrapErr(err)
	}
	g, err := pgx.CollectExactlyOneRow(rows, scanGuardrail)
	return g, wrapErr(err)
}

// CreateGuardrail writes one. ErrConflict when the organization already has
// the slug.
func (s *Store) CreateGuardrail(ctx context.Context, in NewGuardrail) (model.Guardrail, error) {
	rows, err := s.pool.Query(ctx,
		"INSERT INTO organization_guardrails AS gr (organization_id, slug, name, description, applies_to, permissions, created_by) "+
			"VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING "+guardrailColumns,
		in.OrganizationID, in.Slug, in.Name, in.Description, string(in.AppliesTo), in.Permissions, in.CreatedBy)
	if err != nil {
		return model.Guardrail{}, wrapErr(err)
	}
	g, err := pgx.CollectExactlyOneRow(rows, scanGuardrail)
	return g, wrapErr(err)
}

// UpdateGuardrail changes one; a nil field is left alone. ErrNotFound when it
// is gone, ErrConflict when the new slug is taken in the organization.
func (s *Store) UpdateGuardrail(ctx context.Context, orgID uuid.UUID, slug string, in GuardrailPatch) (model.Guardrail, error) {
	var appliesTo *string
	if in.AppliesTo != nil {
		v := string(*in.AppliesTo)
		appliesTo = &v
	}
	rows, err := s.pool.Query(ctx,
		"UPDATE organization_guardrails AS gr SET slug = COALESCE($3, gr.slug), name = COALESCE($4, gr.name), "+
			"description = COALESCE($5, gr.description), applies_to = COALESCE($6, gr.applies_to), "+
			"permissions = COALESCE($7, gr.permissions) "+
			"WHERE gr.organization_id = $1 AND gr.slug = $2 RETURNING "+guardrailColumns,
		orgID, slug, in.Slug, in.Name, in.Description, appliesTo, in.Permissions)
	if err != nil {
		return model.Guardrail{}, wrapErr(err)
	}
	g, err := pgx.CollectExactlyOneRow(rows, scanGuardrail)
	return g, wrapErr(err)
}

// DeleteGuardrail removes one and returns what it removed.
func (s *Store) DeleteGuardrail(ctx context.Context, orgID uuid.UUID, slug string) (model.Guardrail, error) {
	rows, err := s.pool.Query(ctx,
		"DELETE FROM organization_guardrails AS gr WHERE gr.organization_id = $1 AND gr.slug = $2 RETURNING "+guardrailColumns,
		orgID, slug)
	if err != nil {
		return model.Guardrail{}, wrapErr(err)
	}
	g, err := pgx.CollectExactlyOneRow(rows, scanGuardrail)
	return g, wrapErr(err)
}

// guardrailsBinding is the guardrails of the live organization that owns the
// project named by project that bind a principal of the type bound at kind:
// those for that kind and those for every principal.
func guardrailsBinding(project, kind string) string {
	return "gr.organization_id = " + projectOrganization(project) +
		" AND gr.applies_to IN ('" + string(model.GuardrailAll) + "', " + kind + ")"
}
