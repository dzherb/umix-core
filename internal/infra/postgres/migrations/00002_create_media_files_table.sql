-- +goose Up
CREATE TABLE media_files (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    s3_key TEXT NOT NULL UNIQUE,
    mime_type TEXT NOT NULL CHECK (
        mime_type ~ '^[a-z0-9.+-]+/[a-z0-9.+-]+$'
    ),
    size_bytes BIGINT NOT NULL CHECK (
        size_bytes > 0
    )
);

CREATE TRIGGER set_updated_at_trigger
    BEFORE UPDATE
    ON media_files
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();

CREATE INDEX media_files_user_id_created_at_idx
    ON media_files(user_id, created_at DESC);

-- +goose Down
DROP INDEX media_files_user_id_created_at_idx;

DROP TRIGGER set_updated_at_trigger ON media_files;

DROP TABLE media_files;
