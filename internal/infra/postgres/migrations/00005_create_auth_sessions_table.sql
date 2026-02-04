-- +goose Up
CREATE TABLE auth_sessions
(
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    refresh_token_hash TEXT NOT NULL CHECK (
        char_length(refresh_token_hash) = 64  -- sha256
    ),
    revoked_at TIMESTAMPTZ NULL,
    last_refresh_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    user_agent TEXT NOT NULL,
    ip_initial INET NOT NULL,
    ip_last INET NOT NULL
);

CREATE TRIGGER set_updated_at_trigger
    BEFORE UPDATE
    ON auth_sessions
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TRIGGER set_updated_at_trigger ON auth_sessions;

DROP TABLE auth_sessions;