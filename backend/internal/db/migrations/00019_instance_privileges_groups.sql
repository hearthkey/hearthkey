-- +goose Up
-- A group can hold an instance privilege too, so "everybody in platform may
-- create projects" is one grant rather than one per person. It is a higher
-- number than the groups migration because instance_privileges is created by
-- 00018 and goose applies in numeric order: 00016 cannot touch a table that
-- does not exist yet on a fresh database.

ALTER TABLE instance_privileges ADD COLUMN group_id uuid REFERENCES groups (id) ON DELETE CASCADE;
ALTER TABLE instance_privileges DROP CONSTRAINT instance_privileges_one_holder;
ALTER TABLE instance_privileges ADD CONSTRAINT instance_privileges_one_holder CHECK (
    (user_id IS NOT NULL)::int + (group_id IS NOT NULL)::int = 1
);

-- Every read is "what does this holder hold", so the holder leads the index,
-- as it does for a user.
CREATE INDEX instance_privileges_group_idx ON instance_privileges (group_id);

-- +goose Down
ALTER TABLE instance_privileges DROP CONSTRAINT instance_privileges_one_holder;
ALTER TABLE instance_privileges DROP COLUMN group_id;
ALTER TABLE instance_privileges ADD CONSTRAINT instance_privileges_one_holder CHECK (
    (user_id IS NOT NULL)::int = 1
);
