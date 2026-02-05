package drive

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"

	"umix/internal/domain/model"
	"umix/internal/logger"
	"umix/internal/repository"
)

type Cleaner struct {
	log            *slog.Logger
	mediaFilesRepo mediaFilesRepository
	s3Client       s3Client
}

func NewCleaner(
	log *slog.Logger,
	mediaFilesRepo mediaFilesRepository,
	s3Client s3Client) *Cleaner {
	return &Cleaner{
		log:            log,
		mediaFilesRepo: mediaFilesRepo,
		s3Client:       s3Client,
	}
}

const uploadExpiration = mediaFileUploadTTL + (5 * time.Minute) //nolint:mnd

// CleanupExpiredUploads removes expired uploads from S3 and the database.
// The process is non-atomic, DB records without S3 objects are allowed,
// but not vice versa. Failed deletions are retried on subsequent runs.
//
// Assumes a single active cleanup job.
func (c *Cleaner) CleanupExpiredUploads(ctx context.Context) error {
	cutoff := time.Now().Add(-uploadExpiration)
	lastID := uuid.Nil

	totalDeleted := 0

	defer func() {
		c.log.InfoContext(
			ctx,
			"cleanup expired uploads finished",
			slog.Int("total_deleted", totalDeleted),
		)
	}()

	for {
		batch, newLastID, err := c.takeExpiredFromDB(
			ctx,
			cutoff,
			lastID,
		)
		if err != nil {
			return err
		}

		if len(batch) == 0 {
			return nil
		}

		lastID = newLastID

		confirmedIDs := c.deleteFromS3(ctx, batch)

		err = c.deleteFromDB(ctx, confirmedIDs)
		if err != nil {
			return err
		}

		totalDeleted += len(confirmedIDs)
	}
}

const batchSize = 100

func (c *Cleaner) takeExpiredFromDB(
	ctx context.Context,
	cutoff time.Time,
	lastID uuid.UUID,
) ([]*model.MediaFile, uuid.UUID, error) {
	expiredUploads, err := c.mediaFilesRepo.FetchForCleanup(
		ctx,
		repository.FetchForCleanupParams{
			Status:        repository.MediaFileStatusUploading,
			CreatedBefore: cutoff,
			LastID:        lastID,
			Limit:         batchSize,
		},
	)
	if err != nil {
		return nil, uuid.Nil, err
	}

	if len(expiredUploads) == 0 {
		return nil, uuid.Nil, nil
	}

	lastID = expiredUploads[len(expiredUploads)-1].ID

	return expiredUploads, lastID, nil
}

func (c *Cleaner) deleteFromDB(
	ctx context.Context,
	ids []uuid.UUID,
) error {
	if len(ids) == 0 {
		return nil
	}

	return c.mediaFilesRepo.BatchDelete(ctx, ids)
}

func (c *Cleaner) deleteFromS3(
	ctx context.Context,
	batch []*model.MediaFile,
) []uuid.UUID {
	ch := make(chan minio.ObjectInfo)

	objectKeyToMediaID := make(map[string]uuid.UUID, len(batch))
	for _, m := range batch {
		objectKeyToMediaID[buildMediaFileObjectKey(m)] = m.ID
	}

	go func() {
		defer close(ch)

		for k := range objectKeyToMediaID {
			select {
			case <-ctx.Done():
				return
			case ch <- minio.ObjectInfo{Key: k}:
			}
		}
	}()

	errCh := c.s3Client.RemoveObjects(
		ctx,
		mediaFilesBucketName,
		ch,
	)

	failedDeleteIDs := make(map[uuid.UUID]struct{})

	for err := range errCh {
		if isS3NotFoundErr(err.Err) {
			continue
		}

		mediaID := objectKeyToMediaID[err.ObjectName]

		c.log.ErrorContext(
			ctx,
			"failed to remove object from s3",
			logger.ErrorAttr(err.Err),
			slog.String("media_id", mediaID.String()),
			slog.String("object_key", err.ObjectName),
		)

		failedDeleteIDs[mediaID] = struct{}{}
	}

	confirmedDeleteIDs := make([]uuid.UUID, 0, len(batch))
	for _, m := range batch {
		if _, ok := failedDeleteIDs[m.ID]; ok {
			continue
		}

		confirmedDeleteIDs = append(confirmedDeleteIDs, m.ID)
	}

	return confirmedDeleteIDs
}
