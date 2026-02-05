package drive_test

import (
	"bytes"
	"context"
	"crypto/md5" //nolint:gosec
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/minio/minio-go/v7"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	minioTestcontainers "github.com/testcontainers/testcontainers-go/modules/minio"

	"umix/internal/domain/model"
	minioInfra "umix/internal/infra/minio"
	"umix/internal/infra/postgres"
	"umix/internal/logger"
	"umix/internal/repository"
	"umix/internal/service/drive"
	"umix/internal/testkit"
	"umix/pkg/secret"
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

	driveService := drive.New(logger.Noop, s3, db, repo)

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

	driveService := drive.New(logger.Noop, s3, db, repo)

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

	driveService := drive.New(logger.Noop, s3, db, repo)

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

func TestFinalizeMediaUpload_OK(t *testing.T) {
	t.Parallel()

	mediaID := uuid.New()
	userID := uuid.New()

	db := newMockDB(t)
	tx := testkit.NewMockTx(t)
	repo := newMockMediaFilesRepository(t)
	s3 := newMockS3Client(t)

	const (
		size     = 100
		mimeType = drive.MimeTypeImageJpeg
	)

	mediaFromDB := &model.MediaFile{
		ID:        mediaID,
		CreatedAt: time.Now().Add(-10 * time.Second),
		UserID:    userID,
		MimeType:  mimeType,
		SizeBytes: size,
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
			jpegHeader := []byte{
				0xFF, 0xD8, 0xFF, 0xE0, // JPEG magic
				0x00, 0x10, 'J', 'F', 'I', 'F',
			}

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

	driveService := drive.New(logger.Noop, s3, db, repo)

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

	db.EXPECT().
		BeginTx(mock.Anything, mock.Anything).
		Return(tx, nil)

	tx.EXPECT().Rollback(mock.Anything).Return(nil)

	repo.
		EXPECT().
		LockUploading(mock.Anything, mediaID).
		Return(nil, repository.ErrMediaFileNotFound)

	driveService := drive.New(logger.Noop, s3, db, repo)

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

	driveService := drive.New(logger.Noop, s3, db, repo)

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

	driveService := drive.New(logger.Noop, s3, db, repo)

	_, err := driveService.FinalizeMediaUpload(
		context.Background(),
		drive.FinalizeMediaUploadParams{
			UploadID: mediaID,
			UserID:   userID,
		},
	)

	assert.ErrorIs(t, err, drive.ErrFileNotUploaded)
}

type DriveIntegrationTestSuite struct {
	testkit.MigratedPostgresContainerTestSuite

	minioContainer *minioTestcontainers.MinioContainer
	minioCfg       minioInfra.Config

	db           *pgxpool.Pool
	driveService *drive.Drive
	userID       uuid.UUID
	testJPGFile  struct {
		file      *os.File
		size      int64
		mimeType  string
		md5Base64 string
	}
}

const MinioVersion = "RELEASE.2025-09-07T16-13-09Z"
const testJPGFilePath = "../../testkit/testdata/media/image.jpeg"

func (suite *DriveIntegrationTestSuite) SetupSuite() {
	suite.MigratedPostgresContainerTestSuite.SetupSuite()

	minioContainer, err := minioTestcontainers.Run(
		context.Background(),
		"minio/minio:"+MinioVersion,
	)
	if err != nil {
		panic("failed to start minio container: " + err.Error())
	}

	endpoint, err := minioContainer.PortEndpoint(
		context.Background(),
		"9000/tcp",
		"",
	)
	if err != nil {
		panic("failed to get minio endpoint: " + err.Error())
	}

	suite.minioContainer = minioContainer
	suite.minioCfg = minioInfra.Config{
		Endpoint:  endpoint,
		AccessKey: secret.New(minioContainer.Username),
		SecretKey: secret.New(minioContainer.Password),
		UseSSL:    false,
	}

	file, err := os.Open(testJPGFilePath)
	if err != nil {
		panic("failed to open test jpg file: " + err.Error())
	}

	defer func() {
		_ = file.Close()
	}()

	stat, err := file.Stat()
	if err != nil {
		panic("failed to stat test jpg file: " + err.Error())
	}

	hash, err := md5Base64(file)
	if err != nil {
		panic("failed to hash test jpg file: " + err.Error())
	}

	suite.testJPGFile.size = stat.Size()
	suite.testJPGFile.mimeType = drive.MimeTypeImageJpeg
	suite.testJPGFile.md5Base64 = hash
}

func (suite *DriveIntegrationTestSuite) TearDownSuite() {
	suite.MigratedPostgresContainerTestSuite.TearDownSuite()

	err := suite.minioContainer.Terminate(context.Background())
	if err != nil {
		panic("failed to terminate minio container: " + err.Error())
	}
}

func (suite *DriveIntegrationTestSuite) BeforeTest(_, _ string) {
	client, err := minioInfra.NewMinioClient(
		context.Background(),
		logger.Noop,
		suite.minioCfg,
	)
	suite.Require().NoError(err)

	db, err := postgres.NewPool(
		context.Background(),
		postgres.Config{
			DSN: suite.PostgresDSN,
		},
		nil,
	)
	suite.Require().NoError(err)

	suite.db = db
	suite.driveService = drive.New(
		logger.Noop,
		drive.NewS3Client(client),
		db,
		repository.NewMediaFilesRepository(db),
	)

	file, err := os.Open(testJPGFilePath)
	suite.Require().NoError(err)
	suite.testJPGFile.file = file

	user, err := repository.
		NewUsersRepository(suite.db).
		CreateUser(context.Background())
	suite.Require().NoError(err)

	suite.userID = user.ID
}

func (suite *DriveIntegrationTestSuite) AfterTest(_, _ string) {
	suite.db.Close()
	suite.db = nil
	suite.driveService = nil

	err := suite.testJPGFile.file.Close()
	suite.Require().NoError(err)

	suite.testJPGFile.file = nil
}

func md5Base64(r io.Reader) (string, error) {
	h := md5.New() //nolint:gosec
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}

	sum := h.Sum(nil)

	return base64.StdEncoding.EncodeToString(sum), nil
}

func (suite *DriveIntegrationTestSuite) TestFullUploadCycle() {
	upload, err := suite.driveService.InitMediaUpload(
		context.Background(),
		drive.InitMediaUploadParams{
			UserID:    suite.userID,
			MimeType:  suite.testJPGFile.mimeType,
			SizeBytes: suite.testJPGFile.size,
			MD5:       suite.testJPGFile.md5Base64,
		},
	)

	suite.Require().NoError(err)
	suite.Require().Contains(upload.Upload.URL, upload.UploadID.String())
	suite.Require().True(upload.Upload.ExpiresAt.After(time.Now()))

	resp, err := suite.uploadToS3(upload, suite.testJPGFile.file)

	suite.Require().NoError(err)
	suite.Require().NoError(resp.Body.Close())
	suite.Require().Equal(http.StatusOK, resp.StatusCode)

	media, err := suite.driveService.FinalizeMediaUpload(
		context.Background(),
		drive.FinalizeMediaUploadParams{
			UploadID: upload.UploadID,
			UserID:   suite.userID,
		},
	)

	suite.Require().NoError(err)
	suite.Equal(upload.UploadID, media.ID)
	suite.Equal(suite.userID, media.UserID)
}

func (suite *DriveIntegrationTestSuite) TestFinalizeIsIdempotentUnderConcurrency() {
	upload, err := suite.driveService.InitMediaUpload(
		context.Background(),
		drive.InitMediaUploadParams{
			UserID:    suite.userID,
			MimeType:  suite.testJPGFile.mimeType,
			SizeBytes: suite.testJPGFile.size,
			MD5:       suite.testJPGFile.md5Base64,
		},
	)

	suite.Require().NoError(err)

	resp, err := suite.uploadToS3(upload, suite.testJPGFile.file)
	suite.Require().NoError(err)
	suite.Require().Equal(http.StatusOK, resp.StatusCode)

	_ = resp.Body.Close()

	const workers = 100

	start := make(chan struct{})
	results := make(chan error, workers)

	var wg sync.WaitGroup
	wg.Add(workers)

	for range workers {
		go func() {
			defer wg.Done()

			<-start

			_, err := suite.driveService.FinalizeMediaUpload(
				context.Background(),
				drive.FinalizeMediaUploadParams{
					UploadID: upload.UploadID,
					UserID:   suite.userID,
				},
			)

			results <- err
		}()
	}

	close(start)
	wg.Wait()
	close(results)

	var success, failed int

	for err := range results {
		if err == nil {
			success++
		} else {
			suite.ErrorIs(err, drive.ErrUploadNotFound)

			failed++
		}
	}

	suite.Equal(1, success)
	suite.Equal(workers-1, failed)
}

func (suite *DriveIntegrationTestSuite) TestUploadedFileLargerThanExpected() {
	upload, err := suite.driveService.InitMediaUpload(
		context.Background(),
		drive.InitMediaUploadParams{
			UserID:    suite.userID,
			MimeType:  suite.testJPGFile.mimeType,
			SizeBytes: suite.testJPGFile.size - 100,
			MD5:       suite.testJPGFile.md5Base64,
		},
	)

	suite.Require().NoError(err)

	_, err = suite.uploadToS3(upload, suite.testJPGFile.file)
	suite.Require().ErrorContains(err, "ContentLength")
}

func (suite *DriveIntegrationTestSuite) TestUploadedFileHashMismatch() {
	upload, err := suite.driveService.InitMediaUpload(
		context.Background(),
		drive.InitMediaUploadParams{
			UserID:    suite.userID,
			MimeType:  suite.testJPGFile.mimeType,
			SizeBytes: suite.testJPGFile.size,
			MD5:       "pKlj1eo1ZAH9haFcxRo5+A==",
		},
	)

	suite.Require().NoError(err)

	resp, err := suite.uploadToS3(upload, suite.testJPGFile.file)

	suite.Require().NoError(err)
	suite.Require().Equal(http.StatusBadRequest, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)

	suite.Require().NoError(err)
	suite.Require().NoError(resp.Body.Close())
	suite.Require().Contains(string(body), "BadDigest")
}

func (suite *DriveIntegrationTestSuite) TestUploadLinkIsReusable() {
	upload, err := suite.driveService.InitMediaUpload(
		context.Background(),
		drive.InitMediaUploadParams{
			UserID:    suite.userID,
			MimeType:  suite.testJPGFile.mimeType,
			SizeBytes: suite.testJPGFile.size,
			MD5:       suite.testJPGFile.md5Base64,
		},
	)

	suite.Require().NoError(err)

	for range 2 {
		resp, err := suite.uploadToS3(upload, suite.testJPGFile.file)

		suite.Require().NoError(err)
		suite.Require().Equal(http.StatusOK, resp.StatusCode)
	}
}

func (suite *DriveIntegrationTestSuite) TestFinalizeWithoutUpload() {
	upload, err := suite.driveService.InitMediaUpload(
		context.Background(),
		drive.InitMediaUploadParams{
			UserID:    suite.userID,
			MimeType:  suite.testJPGFile.mimeType,
			SizeBytes: suite.testJPGFile.size,
			MD5:       suite.testJPGFile.md5Base64,
		},
	)

	suite.Require().NoError(err)

	_, err = suite.driveService.FinalizeMediaUpload(
		context.Background(),
		drive.FinalizeMediaUploadParams{
			UploadID: upload.UploadID,
			UserID:   suite.userID,
		},
	)

	suite.Require().ErrorIs(err, drive.ErrFileNotUploaded)
}

func (suite *DriveIntegrationTestSuite) uploadToS3(
	upload *model.MediaFileUpload,
	file *os.File,
) (*http.Response, error) {
	suite.T().Helper()

	req, err := http.NewRequest(
		upload.Upload.Method,
		upload.Upload.URL,
		io.NopCloser(file),
	)
	suite.Require().NoError(err)

	_, err = file.Seek(0, 0)
	suite.Require().NoError(err)

	for k, v := range upload.Upload.Headers {
		if k == "Content-Length" {
			size, err := strconv.Atoi(v)
			suite.Require().NoError(err)

			req.ContentLength = int64(size)

			continue
		}

		req.Header.Set(k, v)
	}

	return http.DefaultClient.Do(req)
}

func TestDrive(t *testing.T) {
	testkit.SkipIntegrationTestInShortMode(t)
	t.Parallel()

	suite.Run(t, new(DriveIntegrationTestSuite))
}
