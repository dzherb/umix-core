package drive

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"umix/internal/domain/model"
	"umix/internal/repository"
)

type db interface {
	BeginTx(ctx context.Context, options pgx.TxOptions) (pgx.Tx, error)
}

type mediaFilesRepository interface {
	CreateUploading(
		ctx context.Context,
		params repository.CreateUploadingMediaFileParams,
	) (*model.MediaFile, error)
	LockUploading(
		ctx context.Context,
		id uuid.UUID,
	) (*model.MediaFile, error)
	UpdateStatus(
		ctx context.Context,
		id uuid.UUID,
		from repository.MediaFileStatus,
		to repository.MediaFileStatus,
	) (*model.MediaFile, error)
}

type s3Client interface {
	Presign(
		ctx context.Context,
		method, bucket, key string,
		expires time.Duration,
		reqParams url.Values,
		extraHeaders http.Header,
	) (u *url.URL, err error)
	ObjectRange(
		ctx context.Context,
		bucket, key string,
		from, to int64,
	) (io.ReadCloser, error)
}
