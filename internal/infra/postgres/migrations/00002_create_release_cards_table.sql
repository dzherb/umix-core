-- +goose Up
CREATE TABLE release_cards (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at TIMESTAMPTZ NULL,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    slug TEXT NOT NULL UNIQUE CHECK (
        char_length(slug) BETWEEN 3 AND 20
        AND slug ~ '^[a-z0-9-]+$'
    ),
    content_version INT NOT NULL CHECK (
        content_version = 1
    ),
    content JSONB NOT NULL CHECK (
        jsonb_typeof(content) = 'object'
    )
);

CREATE TRIGGER set_updated_at_trigger
    BEFORE UPDATE
    ON release_cards
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();

CREATE INDEX release_cards_user_id_created_at_idx
    ON release_cards(user_id, created_at DESC);

-- +goose Down
DROP INDEX release_cards_user_id_created_at_idx;

DROP TRIGGER set_updated_at_trigger ON release_cards;

DROP TABLE release_cards;