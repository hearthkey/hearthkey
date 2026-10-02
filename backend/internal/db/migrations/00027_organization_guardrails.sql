-- +goose Up
-- A guardrail is a named, forbid-only rule list an organization binds every
-- principal of one type with, in every project it owns: people, machine
-- identities, or both. It is appended to whatever their roles and privileges
-- grant, and because a forbid always wins, nobody routes around it by holding
-- a different role. It never applies to administering the organization
-- itself, so an organization cannot lock its own administrators out of
-- undoing one. The rules are the project grammar; that every one of them
-- forbids is checked where the document is parsed, as every document's
-- grammar is.
--
-- Purging the organization takes its guardrails with it.
CREATE TABLE organization_guardrails (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid        NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    -- The grammar is model.ValidateSlug's, as a role's.
    slug            text        COLLATE "C" NOT NULL,
    name            text        NOT NULL,
    description     text        NOT NULL DEFAULT '',
    applies_to      text        NOT NULL,
    permissions     jsonb       NOT NULL,
    created_by      uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT organization_guardrails_slug_unique UNIQUE (organization_id, slug),
    CONSTRAINT organization_guardrails_name_length CHECK (char_length(name) BETWEEN 1 AND 64),
    CONSTRAINT organization_guardrails_description_length CHECK (char_length(description) <= 256),
    CONSTRAINT organization_guardrails_applies_to CHECK (applies_to IN ('users', 'identities', 'all')),
    CONSTRAINT organization_guardrails_slug_format CHECK (
        slug ~ '^[a-z0-9]([a-z0-9-]*[a-z0-9])?$'
        AND char_length(slug) <= 64
        AND slug !~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
        AND slug !~ '^[0-9a-f]{32}$'
    )
);

CREATE INDEX organization_guardrails_organization_idx ON organization_guardrails (organization_id);

CREATE TRIGGER organization_guardrails_set_updated_at BEFORE UPDATE ON organization_guardrails
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE organization_guardrails;
