package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"umix/internal/domain/model"
	pgquery "umix/internal/repository/query/gen"
)

var (
	ErrMediaFileNotFound = errors.New("media file not found")
)

type MediaFilesRepository struct {
	postgresRepository
}

func NewMediaFilesRepository(db PGPool) *MediaFilesRepository {
	return &MediaFilesRepository{
		newRepository(db),
	}
}

type CreateUploadingMediaFileParams = pgquery.CreateUploadingMediaFileParams

func (r *MediaFilesRepository) CreateUploading(
	ctx context.Context,
	params CreateUploadingMediaFileParams,
) (*model.MediaFile, error) {
	media, err := r.txAwareQueries(ctx).CreateUploadingMediaFile(ctx, params)
	if err != nil {
		return nil, err
	}

	return mapMediaFile(&media), nil
}

type MediaFileStatus string

const (
	MediaFileStatusUploading MediaFileStatus = "uploading"
	MediaFileStatusReady     MediaFileStatus = "ready"
)

func (r *MediaFilesRepository) UpdateStatus(
	ctx context.Context,
	id uuid.UUID,
	from MediaFileStatus,
	to MediaFileStatus,
) (*model.MediaFile, error) {
	media, err := r.txAwareQueries(ctx).
		UpdateMediaFileStatus(ctx, pgquery.UpdateMediaFileStatusParams{
			ID:   id,
			From: string(from),
			To:   string(to),
		},
		)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errors.Join(ErrMediaFileNotFound, err)
		}

		return nil, err
	}

	return mapMediaFile(&media), nil
}

func (r *MediaFilesRepository) FindByID(
	ctx context.Context,
	id uuid.UUID,
) (*model.MediaFile, error) {
	media, err := r.txAwareQueries(ctx).FindMediaFileByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errors.Join(ErrMediaFileNotFound, err)
		}

		return nil, err
	}

	return mapMediaFile(&media), nil
}

func (r *MediaFilesRepository) LockUploading(
	ctx context.Context,
	id uuid.UUID,
) (*model.MediaFile, error) {
	media, err := r.txAwareQueries(ctx).FindUploadingMediaFileForUpdate(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errors.Join(ErrMediaFileNotFound, err)
		}

		return nil, err
	}

	return mapMediaFile(&media), nil
}

func (r *MediaFilesRepository) Delete(
	ctx context.Context,
	id uuid.UUID,
) error {
	return r.txAwareQueries(ctx).DeleteMediaFile(ctx, id)
}

func mapMediaFile(media *pgquery.MediaFile) *model.MediaFile {
	return &model.MediaFile{
		ID:        media.ID,
		CreatedAt: media.CreatedAt,
		UserID:    media.UserID,
		MimeType:  media.MimeType,
		SizeBytes: media.SizeBytes,
	}
}
