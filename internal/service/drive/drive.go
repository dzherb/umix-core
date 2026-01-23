package drive

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/minio/minio-go/v7"

	"umix/internal/domain/model"
	"umix/internal/logger"
	"umix/internal/repository"
)

var (
	ErrBuildUploadURL       = errors.New("build upload url")
	ErrFileNotUploaded      = errors.New("file not uploaded")
	ErrUploadContractBroken = errors.New("upload contract broken")
	ErrUploadNotFound       = errors.New("upload not found")
)

type Drive struct {
	log            *slog.Logger
	s3Client       s3Client
	db             db
	mediaFilesRepo mediaFilesRepository
}

func New(
	log *slog.Logger,
	s3Client s3Client,
	db db,
	mediaFilesRepo mediaFilesRepository,
) *Drive {
	return &Drive{
		log:            log,
		s3Client:       s3Client,
		db:             db,
		mediaFilesRepo: mediaFilesRepo,
	}
}

type InitMediaUploadParams struct {
	UserID    uuid.UUID
	MimeType  string
	SizeBytes int64
	MD5       string
}

const mediaFilesBucketName = "media"
const mediaFileUploadLinkTTL = 10 * time.Minute

const mediaFileObjectKeyTemplate = "%s/original/file%s"

func (d *Drive) InitMediaUpload( //nolint:funlen
	ctx context.Context,
	params InitMediaUploadParams,
) (*model.MediaFileUpload, error) {
	tx, err := d.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("begin InitMediaUpload transaction: %w", err)
	}

	defer func() {
		err := tx.Rollback(ctx)
		if err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			logger.FromContext(ctx, d.log).Error(
				"error rolling back InitMediaUpload transaction",
				slog.String("error", err.Error()),
			)
		}
	}()

	media, err := d.mediaFilesRepo.CreateUploading(
		repository.TxContext(ctx, tx),
		repository.CreateUploadingMediaFileParams{
			UserID:    params.UserID,
			MimeType:  params.MimeType,
			SizeBytes: params.SizeBytes,
		},
	)
	if err != nil {
		return nil, err
	}

	expiresAt := time.Now().Add(mediaFileUploadLinkTTL)

	const method = http.MethodPut

	// The client must use exactly these headers and values
	// when uploading the file to S3.
	// Otherwise, MinIO will reject the request.
	//
	// We rely on this behavior to enforce content length
	// and checksum validation at upload time.
	headers := http.Header{}
	// Content-Type is not validated by MinIO
	// and is stored as provided by the client,
	// so it is verified explicitly during the finalize step.
	headers.Set("Content-Type", params.MimeType)
	headers.Set("Content-Length", strconv.FormatInt(params.SizeBytes, 10))
	// Ideally, the upload link should be single-use to avoid overwrites.
	// But presigned PUT URLs are valid up until their expiration.
	// That's why we need a md5 check - to prevent the client
	// from swapping the file during the finalization.
	headers.Set("Content-MD5", params.MD5)
	// Also add custom metadata
	headers.Set("X-Amz-Meta-User-Id", params.UserID.String())

	uploadUrl, err := d.s3Client.Presign(
		ctx,
		method,
		mediaFilesBucketName,
		mediaFileObjectKey(media),
		mediaFileUploadLinkTTL,
		nil,
		headers,
	)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBuildUploadURL, err)
	}

	err = tx.Commit(ctx)
	if err != nil {
		return nil, fmt.Errorf("commit InitMediaUpload transaction: %w", err)
	}

	upload := &model.MediaFileUpload{
		// There's no need to have a separate table for uploads yet,
		// so for now always treat media id as upload id
		UploadID: media.ID,
	}
	upload.Upload.URL = uploadUrl.String()
	upload.Upload.Method = method

	upload.Upload.Headers = make(map[string]string, len(headers))
	for k := range headers {
		upload.Upload.Headers[k] = headers.Get(k)
	}

	upload.Upload.ExpiresAt = expiresAt

	return upload, nil
}

type FinalizeMediaUploadParams struct {
	UploadID uuid.UUID
	UserID   uuid.UUID
}

func (d *Drive) FinalizeMediaUpload( //nolint:funlen
	ctx context.Context,
	params FinalizeMediaUploadParams,
) (*model.MediaFile, error) {
	tx, err := d.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("begin FinalizeMediaUpload transaction: %w", err)
	}

	defer func() {
		err := tx.Rollback(ctx)
		if err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			logger.FromContext(ctx, d.log).Error(
				"error rolling back FinalizeMediaUpload transaction",
				slog.String("error", err.Error()),
			)
		}
	}()

	mediaID := params.UploadID

	media, err := d.mediaFilesRepo.LockUploading(
		repository.TxContext(ctx, tx),
		mediaID,
	)
	if err != nil {
		if errors.Is(err, repository.ErrMediaFileNotFound) {
			return nil, errors.Join(ErrUploadNotFound, err)
		}

		return nil, err
	}

	mimeType, err := d.determineS3ObjectMimeType(
		ctx,
		mediaFileObjectKey(media),
	)
	if err != nil {
		if isS3NotFoundErr(err) {
			return nil, errors.Join(ErrFileNotUploaded, err)
		}

		return nil, err
	}

	if mimeType != media.MimeType {
		return nil, fmt.Errorf(
			"%w: expected %s mime type, actual is %s",
			ErrUploadContractBroken, media.MimeType, mimeType,
		)
	}

	media, err = d.mediaFilesRepo.UpdateStatus(
		repository.TxContext(ctx, tx),
		mediaID,
		repository.MediaFileStatusUploading,
		repository.MediaFileStatusReady,
	)
	if err != nil {
		return nil, err
	}

	err = tx.Commit(ctx)
	if err != nil {
		return nil, fmt.Errorf(
			"commit FinalizeMediaUpload transaction: %w",
			err,
		)
	}

	return media, nil
}

func (d *Drive) MediaPublicURL(media *model.MediaFile) string {
	return "/" + mediaFileObjectKey(media)
}

// Determine the MIME type using at most the first 512 bytes.
// Intended as a lightweight sanity check; not a security guarantee.
func (d *Drive) determineS3ObjectMimeType(
	ctx context.Context,
	objectKey string,
) (string, error) {
	const readBytes = 512

	reader, err := d.s3Client.ObjectRange(
		ctx,
		mediaFilesBucketName,
		objectKey,
		0, readBytes-1,
	)
	if err != nil {
		return "", err
	}

	defer func() {
		_ = reader.Close()
	}()

	buf := make([]byte, readBytes)

	n, err := reader.Read(buf)
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}

	return http.DetectContentType(buf[:n]), nil
}

func isS3NotFoundErr(err error) bool {
	var minioErr minio.ErrorResponse

	return errors.As(err, &minioErr) && minioErr.Code == minio.NoSuchKey
}

// Currently supported media types.
const (
	MimeTypeImageJpeg = "image/jpeg"
	MimeTypeImagePng  = "image/png"
	MimeTypeImageWebp = "image/webp"
)

var mimeTypeToExtension = map[string]string{
	MimeTypeImageJpeg: ".jpg",
	MimeTypeImagePng:  ".png",
	MimeTypeImageWebp: ".webp",
}

func mediaFileObjectKey(media *model.MediaFile) string {
	ext := mimeTypeToExtension[media.MimeType]

	return fmt.Sprintf(mediaFileObjectKeyTemplate, media.ID, ext)
}
