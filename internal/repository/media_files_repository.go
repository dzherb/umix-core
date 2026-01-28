package repository

import (
	"context"
	"errors"
	"time"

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

type FindMediaFileByIDParams struct {
	ID     uuid.UUID
	Status MediaFileStatus
}

func (r *MediaFilesRepository) FindByID(
	ctx context.Context,
	params FindMediaFileByIDParams,
) (*model.MediaFile, error) {
	if params.Status == "" {
		params.Status = MediaFileStatusReady
	}

	media, err := r.txAwareQueries(ctx).
		FindMediaFileByID(
			ctx,
			pgquery.FindMediaFileByIDParams{
				ID:     params.ID,
				Status: string(params.Status),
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

func (r *MediaFilesRepository) LockUploading(
	ctx context.Context,
	id uuid.UUID,
) (*model.MediaFile, error) {
	media, err := r.txAwareQueries(ctx).LockUploadingMediaFile(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errors.Join(ErrMediaFileNotFound, err)
		}

		return nil, err
	}

	return mapMediaFile(&media), nil
}

type FetchForCleanupParams struct {
	CreatedBefore time.Time
	Status        MediaFileStatus
	LastID        uuid.UUID
	Limit         int32
}

const defaultFetchForCleanupLimit = 100

func (r *MediaFilesRepository) FetchForCleanup(
	ctx context.Context,
	params FetchForCleanupParams,
) ([]*model.MediaFile, error) {
	if params.Limit <= 0 {
		params.Limit = defaultFetchForCleanupLimit
	}

	media, err := r.txAwareQueries(ctx).
		FetchMediaFilesForCleanup(
			ctx,
			pgquery.FetchMediaFilesForCleanupParams{
				Status:        string(params.Status),
				CreatedBefore: params.CreatedBefore,
				LastID:        params.LastID,
				Limit:         params.Limit,
			},
		)
	if err != nil {
		return nil, err
	}

	res := make([]*model.MediaFile, 0, len(media))

	for _, m := range media {
		res = append(res, mapMediaFile(&m))
	}

	return res, nil
}

func (r *MediaFilesRepository) BatchDelete(
	ctx context.Context,
	ids []uuid.UUID,
) error {
	return r.txAwareQueries(ctx).BatchDeleteMediaFiles(ctx, ids)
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
