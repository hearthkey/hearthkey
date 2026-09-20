-- +goose Up
-- An instance privilege gives one holder an instance permission without making
-- them an administrator, the same idea as a project's additional privileges one
-- level up. Exactly one permission is grantable today: creating projects, which
-- is otherwise an administrator's alone.

CREATE TABLE instance_privileges (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    -- Who holds it. Only a user can today; group_id arrives with groups and
    -- widens the CHECK below, which is what keeps exactly one holder column
    -- set. Deleting the holder takes the grant with it; the anonymising delete
    -- keeps the user row, so it removes the grants itself.
    user_id     uuid        REFERENCES users (id) ON DELETE CASCADE,
    -- The rule list, in the format a role's permissions have. Validation
    -- accepts only [{"subject": "project", "action": ["create"]}] for now, so
    -- this table does not change when more permissions become grantable.
    permissions jsonb       NOT NULL,
    -- The five temporary fields, exactly as membership_roles has them: a flag,
    -- the mode, the range the mode was written as, and the window the server
    -- derived from it. Expiry is a filter in the query that reads the row,
    -- never a job.
    is_temporary                boolean     NOT NULL DEFAULT false,
    temporary_mode              text,
    temporary_range             text,
    temporary_access_start_time timestamptz,
    temporary_access_end_time   timestamptz,
    -- The administrator who granted it. The grant outlives them, so their row
    -- going takes the attribution and not the access.
    created_by  uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT instance_privileges_one_holder CHECK ((user_id IS NOT NULL)::int = 1),
    CONSTRAINT instance_privileges_temporary_window CHECK (
        NOT is_temporary OR (
            temporary_mode IS NOT NULL AND temporary_range IS NOT NULL
            AND temporary_access_start_time IS NOT NULL AND temporary_access_end_time IS NOT NULL
        )
    )
);

-- Every read is "what does this holder hold", so the holder leads the index.
CREATE INDEX instance_privileges_user_idx ON instance_privileges (user_id);

-- +goose Down
DROP TABLE instance_privileges;
