-- +goose Up
CREATE TABLE users
(
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose StatementBegin
CREATE FUNCTION set_updated_at()
    RETURNS TRIGGER AS
        $$
        BEGIN
            IF row(NEW.*) IS DISTINCT FROM row(OLD.*) THEN
                NEW.updated_at = now();
            END IF;
            RETURN NEW;
        END;
        $$
LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER set_updated_at_trigger
    BEFORE UPDATE
    ON users
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TRIGGER set_updated_at_trigger ON users;

DROP FUNCTION set_updated_at();

DROP TABLE users;
