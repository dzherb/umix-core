-- +goose Up
CREATE TABLE media_files (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    status TEXT NOT NULL DEFAULT 'uploading' CHECK (
        status IN ('uploading', 'ready', 'blocked')
    ),
    mime_type TEXT NOT NULL CHECK (
        mime_type IN ('image/jpeg', 'image/png', 'image/webp')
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

-- +goose Down
DROP TRIGGER set_updated_at_trigger ON media_files;

DROP TABLE media_files;
