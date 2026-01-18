-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION check_release_links(links TEXT[])
    RETURNS BOOLEAN IMMUTABLE AS
        $$
        SELECT coalesce(
            bool_and(char_length(l) BETWEEN 1 AND 300),
            TRUE
        )
        FROM unnest(links) AS l;
        $$ LANGUAGE sql;
-- +goose StatementEnd

CREATE TABLE release_pages (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at TIMESTAMPTZ NULL,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    slug TEXT NOT NULL UNIQUE CHECK (
        char_length(slug) BETWEEN 3 AND 20
        AND slug ~ '^[a-z0-9-]+$'
    ),
    cover_media_id UUID NOT NULL REFERENCES media_files(id) ON DELETE RESTRICT,
    artist TEXT NOT NULL CHECK (
        char_length(title) <= 100
    ),
    title TEXT NOT NULL CHECK (
        char_length(title) BETWEEN 1 AND 100
    ),
    links TEXT[] NOT NULL DEFAULT '{}' CHECK (
        check_release_links(links)
    )
);

CREATE TRIGGER set_updated_at_trigger
    BEFORE UPDATE
    ON release_pages
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();

CREATE INDEX release_cards_user_id_created_at_idx
    ON release_pages(user_id, created_at DESC);

-- +goose Down
DROP INDEX release_cards_user_id_created_at_idx;

DROP TRIGGER set_updated_at_trigger ON release_pages;

DROP TABLE release_pages;

DROP FUNCTION check_release_links;