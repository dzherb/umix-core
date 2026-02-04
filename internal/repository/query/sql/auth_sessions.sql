-- name: CreateAuthSessionWithID :one
INSERT INTO auth_sessions (
    id,
    user_id,
    refresh_token_hash,
    user_agent,
    ip_initial,
    ip_last
)
VALUES ($1, $2, $3, $4, sqlc.arg('IP'), sqlc.arg('IP')) RETURNING *;

-- name: LockActiveAuthSession :one
SELECT *
FROM auth_sessions
WHERE id = $1
  AND revoked_at IS NULL
  AND refresh_token_hash = $2
  AND last_refresh_at > (now() - sqlc.arg('maxIdle')::INTERVAL)
FOR UPDATE;

-- name: RefreshAuthSession :exec
UPDATE auth_sessions
SET refresh_token_hash = $2,
    last_refresh_at = now(),
    ip_last = sqlc.arg('IP')::INET
WHERE id = $1
  AND revoked_at IS NULL;

-- name: RevokeAuthSession :execrows
UPDATE auth_sessions
SET revoked_at = now()
WHERE id = $1
  AND user_id = $2
  AND revoked_at IS NULL;