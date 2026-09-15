-- +goose Up
-- The key grammar became operator policy (HEARTHKEY_KEY_CHECK_*), checked in
-- model.KeyPolicy before a write. The constraint keeps only the rules no
-- policy can turn off: non-empty, at most 256 characters, and no * because
-- that is the allow-pattern wildcard. Keys stay collated "C": byte order is
-- what the prefix predicates and listings want whatever the characters.
ALTER TABLE secrets DROP CONSTRAINT secrets_key_format;
ALTER TABLE secrets ADD CONSTRAINT secrets_key_format CHECK (
    length(key) BETWEEN 1 AND 256
    AND position('*' IN key) = 0
);

-- +goose Down
-- Fails if a key written under a relaxed policy is still live; delete or
-- rename those first.
ALTER TABLE secrets DROP CONSTRAINT secrets_key_format;
ALTER TABLE secrets ADD CONSTRAINT secrets_key_format CHECK (
    length(key) <= 256
    AND key ~ '^[A-Za-z0-9_][A-Za-z0-9_.-]*(/[A-Za-z0-9_][A-Za-z0-9_.-]*)*$'
);
