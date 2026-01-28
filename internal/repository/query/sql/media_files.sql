-- name: CreateUploadingMediaFile :one
INSERT INTO media_files (
    user_id,
    status,
    mime_type,
    size_bytes
)
VALUES ($1, 'uploading', $2, $3) RETURNING *;

-- name: UpdateMediaFileStatus :one
UPDATE media_files
SET status = sqlc.arg('to')
WHERE id = $1
  AND status = sqlc.arg('from') RETURNING *;

-- name: FindMediaFileByID :one
SELECT *
FROM media_files
WHERE id = $1
  AND status = $2;

-- name: LockUploadingMediaFile :one
SELECT *
FROM media_files
WHERE id = $1
  AND status = 'uploading'
FOR UPDATE;

-- name: FetchMediaFilesForCleanup :many
SELECT *
FROM media_files
WHERE status = sqlc.arg('status')
  AND created_at < sqlc.arg('createdBefore')
  AND id > sqlc.arg('lastID')
ORDER BY id
LIMIT sqlc.arg('limit');

-- name: BatchDeleteMediaFiles :exec
DELETE FROM media_files
WHERE id = any(sqlc.arg('ids')::UUID[]);