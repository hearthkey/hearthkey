-- +goose Up
-- One profile photo per person, in Postgres: a few tens of kilobytes each,
-- inside the one backup that already matters, with no second service to run
-- and no volume to mount.
--
-- Only the server's own re-encoding is ever stored: the upload is decoded,
-- cropped square from the centre, scaled to 256 by 256, flattened onto white
-- and written back out as JPEG, so what is served is bytes this server
-- produced rather than bytes an uploader chose, with no EXIF (the GPS
-- position phones embed included) and a bounded size.
CREATE TABLE user_photos (
    user_id      uuid        PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    -- What is in bytes. Always image/jpeg today; the column names the format
    -- so that a second one needs a migration rather than a guess on read.
    content_type text        NOT NULL,
    bytes        bytea       NOT NULL,
    -- The SHA-256 of bytes. Its first four bytes are the version in photoUrl,
    -- so a changed photo is a changed URL and the response can be cached for
    -- a year.
    sha256       bytea       NOT NULL,
    updated_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT user_photos_content_type CHECK (content_type = 'image/jpeg'),
    CONSTRAINT user_photos_sha256 CHECK (octet_length(sha256) = 32),
    CONSTRAINT user_photos_bytes_present CHECK (octet_length(bytes) > 0)
);

-- The cascade catches a row that is really deleted; deleting a person
-- anonymises their row in place instead, so store.AnonymiseUser removes the
-- photo in the same transaction.

CREATE TRIGGER user_photos_set_updated_at BEFORE UPDATE ON user_photos
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE user_photos;
