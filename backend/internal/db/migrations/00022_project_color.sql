-- +goose Up
-- The colour a project is shown in, stored so that every client agrees on
-- it. The projects already there are spread across the ten by their slug;
-- a new one is given one by the service, so the column has no default.
ALTER TABLE projects ADD COLUMN color text;

UPDATE projects SET color = (ARRAY['red', 'orange', 'amber', 'lime', 'green', 'teal', 'sky', 'blue', 'violet', 'pink'])[1 + abs(hashtext(slug::text)) % 10];

ALTER TABLE projects ALTER COLUMN color SET NOT NULL,
    ADD CONSTRAINT projects_color_value
        CHECK (color IN ('red', 'orange', 'amber', 'lime', 'green', 'teal', 'sky', 'blue', 'violet', 'pink'));

-- +goose Down
ALTER TABLE projects DROP COLUMN color;
