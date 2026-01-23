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
WHERE id = $1 AND status = sqlc.arg('from') RETURNING *;

-- name: FindReadyMediaFileByID :one
SELECT *
FROM media_files
WHERE id = $1
  AND status = 'ready';

-- name: LockUploadingMediaFile :one
SELECT *
FROM media_files
WHERE id = $1
  AND status = 'uploading'
FOR UPDATE;

-- name: DeleteMediaFile :exec
DELETE
FROM media_files
WHERE id = $1;
