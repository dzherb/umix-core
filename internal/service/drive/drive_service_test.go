package drive_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/minio/minio-go/v7"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"umix/internal/domain/model"
	"umix/internal/job"
	"umix/internal/job/jobdef"
	"umix/internal/logger"
	"umix/internal/repository"
	"umix/internal/service/drive"
	"umix/internal/testkit"
)

func TestMediaObjectKey(t *testing.T) {
	t.Parallel()

	mediaID := uuid.New()

	cases := []struct {
		media    *model.MediaFile
		expected string
	}{
		{
			&model.MediaFile{
				ID:       mediaID,
				MimeType: drive.MimeTypeImagePng,
			},
			mediaID.String() + "/original/file.png",
		},
		{
			&model.MediaFile{
				ID:       mediaID,
				MimeType: drive.MimeTypeImageJpeg,
			},
			mediaID.String() + "/original/file.jpg",
		},
		{
			&model.MediaFile{
				ID:       mediaID,
				MimeType: drive.MimeTypeImageWebp,
			},
			mediaID.String() + "/original/file.webp",
		},
		{
			&model.MediaFile{
				ID:       mediaID,
				MimeType: "unexpected",
			},
			mediaID.String() + "/original/file",
		},
	}

	for _, c := range cases {
		t.Run(c.media.MimeType, func(t *testing.T) {
			t.Parallel()

			key := drive.BuildMediaFileObjectKey(c.media)

			assert.Equal(t, c.expected, key)
		})
	}
}

func TestInitMediaUpload_OK(t *testing.T) {
	t.Parallel()

	mediaID := uuid.New()
	userID := uuid.New()

	const (
		mimeType = drive.MimeTypeImagePng
		size     = 1000
	)

	mediaFromDB := &model.MediaFile{
		ID:        mediaID,
		CreatedAt: time.Now().Add(-10 * time.Second),
		UserID:    userID,
		MimeType:  mimeType,
		SizeBytes: size,
	}

	db := newMockDB(t)
	tx := testkit.NewMockTx(t)
	repo := newMockMediaFilesRepository(t)
	s3 := newMockS3Client(t)
	dispatcher := newMockJobDispatcher(t)

	beginCall := db.EXPECT().
		BeginTx(mock.Anything, pgx.TxOptions{}).
		Return(tx, nil).
		Once()

	commitCall := tx.EXPECT().
		Commit(mock.Anything).
		Return(nil).
		Once().
		NotBefore(beginCall)

	tx.EXPECT().
		Rollback(mock.Anything).
		Return(pgx.ErrTxClosed).
		Once().
		NotBefore(commitCall)

	repo.EXPECT().
		CreateUploading(
			mock.Anything,
			repository.CreateUploadingMediaFileParams{
				UserID:    userID,
				MimeType:  mimeType,
				SizeBytes: size,
			},
		).
		Return(mediaFromDB, nil)

	s3.EXPECT().
		Presign(
			mock.Anything,
			http.MethodPut,
			drive.MediaFilesBucketName,
			drive.BuildMediaFileObjectKey(mediaFromDB),
			drive.MediaFileUploadTTL,
			url.Values(nil),
			mock.Anything,
		).
		RunAndReturn(
			func(
				_ context.Context,
				_ string,
				bucket string,
				key string,
				_ time.Duration,
				_ url.Values,
				_ http.Header,
			) (*url.URL, error) {
				return url.Parse(
					fmt.Sprintf("http://cdn.example.com/%s/%s", bucket, key),
				)
			},
		)

	driveService := drive.New(
		logger.Noop,
		s3,
		db,
		repo,
		dispatcher,
	)

	upload, err := driveService.InitMediaUpload(
		context.Background(),
		drive.InitMediaUploadParams{
			UserID:    userID,
			MimeType:  mimeType,
			SizeBytes: size,
			MD5:       "pKlh1eo1ZAH9haFcxRo5+A==",
		},
	)

	require.NoError(t, err)

	assert.Equal(t, mediaID, upload.UploadID)
	assert.Contains(t, upload.Upload.URL, mediaID.String())

	userIDHeader, ok := upload.Upload.Headers["X-Amz-Meta-User-Id"]
	require.True(t, ok, "should have X-Amz-Meta-User-Id header")

	assert.Equal(t, userID.String(), userIDHeader)
}

func TestInitMediaUpload_CreateUploadingFails(t *testing.T) {
	t.Parallel()

	userID := uuid.New()

	const (
		mimeType = drive.MimeTypeImagePng
		size     = 1000
	)

	db := newMockDB(t)
	tx := testkit.NewMockTx(t)
	repo := newMockMediaFilesRepository(t)
	s3 := newMockS3Client(t)
	dispatcher := newMockJobDispatcher(t)

	db.EXPECT().BeginTx(mock.Anything, pgx.TxOptions{}).Return(tx, nil)
	tx.EXPECT().Rollback(mock.Anything).Return(nil)

	dbErr := errors.New("db failure")

	repo.EXPECT().CreateUploading(
		mock.Anything,
		repository.CreateUploadingMediaFileParams{
			UserID:    userID,
			MimeType:  mimeType,
			SizeBytes: size,
		},
	).Return(nil, dbErr)

	driveService := drive.New(
		logger.Noop,
		s3,
		db,
		repo,
		dispatcher,
	)

	_, err := driveService.InitMediaUpload(
		context.Background(),
		drive.InitMediaUploadParams{
			UserID:    userID,
			MimeType:  mimeType,
			SizeBytes: size,
			MD5:       "pKlh1eo1ZAH9haFcxRo5+A==",
		},
	)

	require.ErrorIs(t, err, dbErr)
}

func TestInitMediaUpload_PresignFails(t *testing.T) {
	t.Parallel()

	mediaID := uuid.New()
	userID := uuid.New()

	const (
		mimeType = drive.MimeTypeImagePng
		size     = 1000
	)

	mediaFromDB := &model.MediaFile{
		ID:        mediaID,
		CreatedAt: time.Now().Add(-10 * time.Second),
		UserID:    userID,
		MimeType:  mimeType,
		SizeBytes: size,
	}

	db := newMockDB(t)
	tx := testkit.NewMockTx(t)
	repo := newMockMediaFilesRepository(t)
	s3 := newMockS3Client(t)
	dispatcher := newMockJobDispatcher(t)

	db.EXPECT().BeginTx(mock.Anything, pgx.TxOptions{}).Return(tx, nil)
	tx.EXPECT().Rollback(mock.Anything).Return(nil)

	repo.EXPECT().CreateUploading(
		mock.Anything,
		repository.CreateUploadingMediaFileParams{
			UserID:    userID,
			MimeType:  mimeType,
			SizeBytes: size,
		},
	).Return(mediaFromDB, nil)

	s3Err := errors.New("s3 failure")

	s3.EXPECT().Presign(
		mock.Anything,
		http.MethodPut,
		drive.MediaFilesBucketName,
		drive.BuildMediaFileObjectKey(mediaFromDB),
		drive.MediaFileUploadTTL,
		url.Values(nil),
		mock.Anything,
	).Return(nil, s3Err)

	driveService := drive.New(
		logger.Noop,
		s3,
		db,
		repo,
		dispatcher,
	)

	_, err := driveService.InitMediaUpload(
		context.Background(),
		drive.InitMediaUploadParams{
			UserID:    userID,
			MimeType:  mimeType,
			SizeBytes: size,
			MD5:       "pKlh1eo1ZAH9haFcxRo5+A==",
		},
	)

	require.ErrorIs(t, err, s3Err)
}

var jpegHeader = []byte{
	0xFF, 0xD8, 0xFF, 0xE0, // JPEG magic
	0x00, 0x10, 'J', 'F', 'I', 'F',
}

func TestFinalizeMediaUpload_OK(t *testing.T) {
	t.Parallel()

	mediaID := uuid.New()
	userID := uuid.New()

	db := newMockDB(t)
	tx := testkit.NewMockTx(t)
	repo := newMockMediaFilesRepository(t)
	s3 := newMockS3Client(t)
	dispatcher := newMockJobDispatcher(t)

	mediaFromDB := &model.MediaFile{
		ID:        mediaID,
		CreatedAt: time.Now().Add(-10 * time.Second),
		UserID:    userID,
		MimeType:  drive.MimeTypeImageJpeg,
		SizeBytes: 100,
	}

	db.EXPECT().
		BeginTx(mock.Anything, mock.Anything).
		Return(tx, nil).
		Once()

	commitCall := tx.EXPECT().
		Commit(mock.Anything).
		Return(nil).
		Once()

	tx.EXPECT().
		Rollback(mock.Anything).
		Return(pgx.ErrTxClosed).
		Once().
		NotBefore(commitCall)

	repo.
		EXPECT().
		LockUploading(mock.Anything, mediaID).
		Return(mediaFromDB, nil)

	s3.
		EXPECT().
		GetObjectRange(
			mock.Anything,
			drive.MediaFilesBucketName,
			drive.BuildMediaFileObjectKey(mediaFromDB),
			int64(0), mock.Anything,
		).
		RunAndReturn(func(
			ctx context.Context,
			bucket string,
			key string,
			from int64,
			to int64,
		) (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(jpegHeader)), nil
		})

	repo.
		EXPECT().
		UpdateStatus(
			mock.Anything,
			mediaID,
			repository.MediaFileStatusUploading,
			repository.MediaFileStatusReady,
		).
		Return(mediaFromDB, nil)

	dispatcher.EXPECT().
		Dispatch(
			mock.Anything,
			&jobdef.CheckMediaFile{MediaID: mediaID},
			job.DispatchOptions{},
		).
		Return(nil)

	driveService := drive.New(
		logger.Noop,
		s3,
		db,
		repo,
		dispatcher,
	)

	media, err := driveService.FinalizeMediaUpload(
		context.Background(),
		drive.FinalizeMediaUploadParams{
			UploadID: mediaID,
			UserID:   userID,
		},
	)

	require.NoError(t, err)
	assert.Equal(t, mediaID, media.ID)
}

func TestFinalizeMediaUpload_MediaNotFound(t *testing.T) {
	t.Parallel()

	mediaID := uuid.New()
	userID := uuid.New()

	db := newMockDB(t)
	tx := testkit.NewMockTx(t)
	repo := newMockMediaFilesRepository(t)
	s3 := newMockS3Client(t)
	dispatcher := newMockJobDispatcher(t)

	db.EXPECT().
		BeginTx(mock.Anything, mock.Anything).
		Return(tx, nil)

	tx.EXPECT().Rollback(mock.Anything).Return(nil)

	repo.
		EXPECT().
		LockUploading(mock.Anything, mediaID).
		Return(nil, repository.ErrMediaFileNotFound)

	driveService := drive.New(
		logger.Noop,
		s3,
		db,
		repo,
		dispatcher,
	)

	_, err := driveService.FinalizeMediaUpload(
		context.Background(),
		drive.FinalizeMediaUploadParams{
			UploadID: mediaID,
			UserID:   userID,
		},
	)

	require.ErrorIs(t, err, drive.ErrUploadNotFound)
}

func TestFinalizeMediaUpload_UploadExpired(t *testing.T) {
	t.Parallel()

	mediaID := uuid.New()
	userID := uuid.New()

	db := newMockDB(t)
	tx := testkit.NewMockTx(t)
	repo := newMockMediaFilesRepository(t)
	s3 := newMockS3Client(t)
	dispatcher := newMockJobDispatcher(t)

	db.EXPECT().
		BeginTx(mock.Anything, mock.Anything).
		Return(tx, nil)

	tx.EXPECT().Rollback(mock.Anything).Return(nil)

	repo.
		EXPECT().
		LockUploading(mock.Anything, mediaID).
		Return(
			&model.MediaFile{
				ID: mediaID,
				CreatedAt: time.Now().
					Add(-drive.MediaFileUploadTTL - time.Second),
				UserID:    userID,
				MimeType:  drive.MimeTypeImageJpeg,
				SizeBytes: 100,
			},
			nil,
		)

	driveService := drive.New(
		logger.Noop,
		s3,
		db,
		repo,
		dispatcher,
	)

	_, err := driveService.FinalizeMediaUpload(
		context.Background(),
		drive.FinalizeMediaUploadParams{
			UploadID: mediaID,
			UserID:   userID,
		},
	)

	require.ErrorIs(t, err, drive.ErrUploadNotFound)
}

func TestFinalizeMediaUpload_FileNotUploaded(t *testing.T) {
	t.Parallel()

	mediaID := uuid.New()
	userID := uuid.New()

	mediaFromDB := &model.MediaFile{
		ID:        mediaID,
		CreatedAt: time.Now().Add(-10 * time.Second),
		UserID:    userID,
		MimeType:  drive.MimeTypeImageJpeg,
		SizeBytes: 100,
	}

	db := newMockDB(t)
	tx := testkit.NewMockTx(t)
	repo := newMockMediaFilesRepository(t)
	s3 := newMockS3Client(t)
	dispatcher := newMockJobDispatcher(t)

	db.
		EXPECT().
		BeginTx(mock.Anything, mock.Anything).
		Return(tx, nil)

	tx.EXPECT().Rollback(mock.Anything).Return(nil)

	repo.
		EXPECT().
		LockUploading(mock.Anything, mediaID).
		Return(mediaFromDB, nil)

	s3.
		EXPECT().
		GetObjectRange(
			mock.Anything,
			drive.MediaFilesBucketName,
			drive.BuildMediaFileObjectKey(mediaFromDB),
			int64(0), mock.Anything,
		).
		Return(
			nil,
			minio.ErrorResponse{
				Code: minio.NoSuchKey,
			},
		)

	driveService := drive.New(
		logger.Noop,
		s3,
		db,
		repo,
		dispatcher,
	)

	_, err := driveService.FinalizeMediaUpload(
		context.Background(),
		drive.FinalizeMediaUploadParams{
			UploadID: mediaID,
			UserID:   userID,
		},
	)

	assert.ErrorIs(t, err, drive.ErrFileNotUploaded)
}

func TestFinalizeMediaUpload_DispatchFailed(t *testing.T) {
	t.Parallel()

	mediaID := uuid.New()
	userID := uuid.New()

	db := newMockDB(t)
	tx := testkit.NewMockTx(t)
	repo := newMockMediaFilesRepository(t)
	s3 := newMockS3Client(t)
	dispatcher := newMockJobDispatcher(t)

	mediaFromDB := &model.MediaFile{
		ID:        mediaID,
		CreatedAt: time.Now().Add(-10 * time.Second),
		UserID:    userID,
		MimeType:  drive.MimeTypeImageJpeg,
		SizeBytes: 100,
	}

	db.EXPECT().
		BeginTx(mock.Anything, mock.Anything).
		Return(tx, nil).
		Once()

	tx.EXPECT().
		Rollback(mock.Anything).
		Return(nil)

	repo.
		EXPECT().
		LockUploading(mock.Anything, mediaID).
		Return(mediaFromDB, nil)

	s3.
		EXPECT().
		GetObjectRange(
			mock.Anything,
			drive.MediaFilesBucketName,
			drive.BuildMediaFileObjectKey(mediaFromDB),
			int64(0), mock.Anything,
		).
		RunAndReturn(func(
			ctx context.Context,
			bucket string,
			key string,
			from int64,
			to int64,
		) (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(jpegHeader)), nil
		})

	repo.
		EXPECT().
		UpdateStatus(
			mock.Anything,
			mediaID,
			repository.MediaFileStatusUploading,
			repository.MediaFileStatusReady,
		).
		Return(mediaFromDB, nil)

	dispatcher.EXPECT().
		Dispatch(
			mock.Anything,
			&jobdef.CheckMediaFile{MediaID: mediaID},
			job.DispatchOptions{},
		).
		Return(fmt.Errorf("dispatch error"))

	driveService := drive.New(
		logger.Noop,
		s3,
		db,
		repo,
		dispatcher,
	)

	_, err := driveService.FinalizeMediaUpload(
		context.Background(),
		drive.FinalizeMediaUploadParams{
			UploadID: mediaID,
			UserID:   userID,
		},
	)

	require.ErrorContains(t, err, "dispatch error")
}
