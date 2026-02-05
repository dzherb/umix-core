package drive_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"umix/internal/domain/model"
	"umix/internal/logger"
	"umix/internal/repository"
	"umix/internal/service/drive"
)

func TestCleanupExpiredUploads_Empty(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	repo := newMockMediaFilesRepository(t)
	s3 := newMockS3Client(t)

	repo.EXPECT().
		FetchForCleanup(mock.Anything, mock.Anything).
		Return([]*model.MediaFile{}, nil).
		Once()

	c := drive.NewCleaner(logger.Noop, repo, s3)

	err := c.CleanupExpiredUploads(ctx)
	require.NoError(t, err)
}

func TestCleanupExpiredUploads_SingleBatch(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	id1 := uuid.New()
	id2 := uuid.New()

	repo := newMockMediaFilesRepository(t)
	s3 := newMockS3Client(t)

	repo.EXPECT().
		FetchForCleanup(mock.Anything, mock.Anything).
		Return([]*model.MediaFile{
			{ID: id1},
			{ID: id2},
		}, nil).
		Once()

	repo.EXPECT().
		FetchForCleanup(mock.Anything, mock.Anything).
		Return([]*model.MediaFile{}, nil).
		Once()

	repo.EXPECT().
		BatchDelete(mock.Anything, []uuid.UUID{id1, id2}).
		Return(nil).
		Once()

	errCh := make(chan minio.RemoveObjectError)
	close(errCh)

	s3.EXPECT().
		RemoveObjects(mock.Anything, mock.Anything, mock.Anything).
		Return(errCh).
		Once()

	c := drive.NewCleaner(logger.Noop, repo, s3)

	err := c.CleanupExpiredUploads(ctx)
	require.NoError(t, err)
}

func TestCleanupExpiredUploads_MultipleBatches(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	id1 := uuid.New()
	id2 := uuid.New()
	id3 := uuid.New()

	repo := newMockMediaFilesRepository(t)
	s3 := newMockS3Client(t)

	repo.EXPECT().
		FetchForCleanup(mock.Anything,
			mock.MatchedBy(func(p repository.FetchForCleanupParams) bool {
				return p.LastID == uuid.Nil
			}),
		).
		Return([]*model.MediaFile{
			{ID: id1},
			{ID: id2},
		}, nil).
		Once()

	repo.EXPECT().
		FetchForCleanup(mock.Anything,
			mock.MatchedBy(func(p repository.FetchForCleanupParams) bool {
				return p.LastID == id2
			}),
		).
		Return([]*model.MediaFile{
			{ID: id3},
		}, nil).
		Once()

	repo.EXPECT().
		FetchForCleanup(mock.Anything, mock.Anything).
		Return([]*model.MediaFile{}, nil).
		Once()

	repo.EXPECT().
		BatchDelete(mock.Anything, mock.Anything).
		Return(nil).
		Times(2)

	errCh := make(chan minio.RemoveObjectError)
	close(errCh)

	s3.EXPECT().
		RemoveObjects(mock.Anything, mock.Anything, mock.Anything).
		Return(errCh).
		Times(2)

	c := drive.NewCleaner(logger.Noop, repo, s3)

	err := c.CleanupExpiredUploads(ctx)
	require.NoError(t, err)
}

func TestCleanupExpiredUploads_S3NotFoundIsOk(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	id := uuid.New()
	m := &model.MediaFile{ID: id}
	key := drive.BuildMediaFileObjectKey(m)

	repo := newMockMediaFilesRepository(t)
	s3 := newMockS3Client(t)

	repo.EXPECT().
		FetchForCleanup(mock.Anything, mock.Anything).
		Return([]*model.MediaFile{m}, nil).
		Once()

	repo.EXPECT().
		FetchForCleanup(mock.Anything, mock.Anything).
		Return([]*model.MediaFile{}, nil).
		Once()

	repo.EXPECT().
		BatchDelete(mock.Anything, []uuid.UUID{id}).
		Return(nil).
		Once()

	errCh := make(chan minio.RemoveObjectError, 1)
	errCh <- minio.RemoveObjectError{
		ObjectName: key,
		Err: minio.ErrorResponse{
			Code: minio.NoSuchKey,
		},
	}

	close(errCh)

	s3.EXPECT().
		RemoveObjects(mock.Anything, mock.Anything, mock.Anything).
		Return(errCh).
		Once()

	c := drive.NewCleaner(logger.Noop, repo, s3)

	err := c.CleanupExpiredUploads(ctx)
	require.NoError(t, err)
}

func TestCleanupExpiredUploads_S3ErrorSkipsDBDelete(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	id := uuid.New()
	m := &model.MediaFile{ID: id}
	key := drive.BuildMediaFileObjectKey(m)

	repo := newMockMediaFilesRepository(t)
	s3 := newMockS3Client(t)

	repo.EXPECT().
		FetchForCleanup(mock.Anything, mock.Anything).
		Return([]*model.MediaFile{m}, nil).
		Once()

	repo.EXPECT().
		FetchForCleanup(mock.Anything, mock.Anything).
		Return([]*model.MediaFile{}, nil).
		Once()

	errCh := make(chan minio.RemoveObjectError, 1)
	errCh <- minio.RemoveObjectError{
		ObjectName: key,
		Err:        errors.New("s3 boom"),
	}

	close(errCh)

	s3.EXPECT().
		RemoveObjects(mock.Anything, mock.Anything, mock.Anything).
		Return(errCh).
		Once()

	c := drive.NewCleaner(logger.Noop, repo, s3)

	err := c.CleanupExpiredUploads(ctx)
	require.NoError(t, err)
}

func TestCleanupExpiredUploads_FetchError(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	repo := newMockMediaFilesRepository(t)
	s3 := newMockS3Client(t)

	repo.EXPECT().
		FetchForCleanup(mock.Anything, mock.Anything).
		Return(nil, errors.New("db error")).
		Once()

	c := drive.NewCleaner(logger.Noop, repo, s3)

	err := c.CleanupExpiredUploads(ctx)
	require.Error(t, err)
}

func TestCleanupExpiredUploads_BatchDeleteError(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	id := uuid.New()

	repo := newMockMediaFilesRepository(t)
	s3 := newMockS3Client(t)

	repo.EXPECT().
		FetchForCleanup(mock.Anything, mock.Anything).
		Return([]*model.MediaFile{{ID: id}}, nil).
		Once()

	repo.EXPECT().
		BatchDelete(mock.Anything, []uuid.UUID{id}).
		Return(errors.New("delete failed")).
		Once()

	errCh := make(chan minio.RemoveObjectError)
	close(errCh)

	s3.EXPECT().
		RemoveObjects(mock.Anything, mock.Anything, mock.Anything).
		Return(errCh).
		Once()

	c := drive.NewCleaner(logger.Noop, repo, s3)

	err := c.CleanupExpiredUploads(ctx)
	require.Error(t, err)
}
