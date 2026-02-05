package drive_test

import (
	"context"
	"crypto/md5" //nolint:gosec
	"encoding/base64"
	"io"
	"net/http"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/suite"
	"github.com/testcontainers/testcontainers-go/modules/minio"

	"umix/internal/domain/model"
	minioInfra "umix/internal/infra/minio"
	"umix/internal/infra/postgres"
	"umix/internal/job"
	"umix/internal/job/handler"
	"umix/internal/logger"
	"umix/internal/repository"
	"umix/internal/service/drive"
	"umix/internal/testkit"
	"umix/pkg/secret"
)

type DriveIntegrationTestSuite struct {
	testkit.MigratedPostgresContainerTestSuite

	minioContainer *minio.MinioContainer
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

	minioContainer, err := minio.Run(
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

	jobBackend := job.NewImmediateBackend()

	err = job.RegisterHandler(
		context.Background(),
		logger.Noop,
		jobBackend,
		handler.NewCheckMediaFileHandler(),
	)
	suite.Require().NoError(err)

	suite.db = db
	suite.driveService = drive.New(
		logger.Noop,
		drive.NewS3Client(client),
		db,
		repository.NewMediaFilesRepository(db),
		job.NewDispatcher(logger.Noop, jobBackend),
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
