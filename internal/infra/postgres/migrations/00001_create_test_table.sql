-- +goose Up
CREATE TABLE tests
(
    id         SERIAL PRIMARY KEY,
    f1         TEXT                      NOT NULL,
    created_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    updated_at TIMESTAMPTZ DEFAULT now() NOT NULL
)

-- +goose Down
DROP TABLE tests