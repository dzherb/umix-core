-- +goose Up
CREATE INDEX media_files_uploading_id_idx
    ON media_files(id ASC)
    WHERE status = 'uploading';

-- +goose Down
DROP INDEX media_files_uploading_id_idx;
