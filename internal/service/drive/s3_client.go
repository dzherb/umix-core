package drive

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/minio/minio-go/v7"
)

// S3Client is a thin wrapper around minio.Client used to decouple
// drive logic from MinIO and simplify testing.
type S3Client struct {
	client *minio.Client
}

func NewS3Client(client *minio.Client) *S3Client {
	return &S3Client{client}
}

func (c *S3Client) Presign(
	ctx context.Context,
	method, bucketName, objectName string,
	expires time.Duration,
	reqParams url.Values,
	extraHeaders http.Header,
) (u *url.URL, err error) {
	return c.client.PresignHeader(
		ctx,
		method,
		bucketName,
		objectName,
		expires,
		reqParams,
		extraHeaders,
	)
}

func (c *S3Client) ObjectRange(
	ctx context.Context,
	bucket, key string,
	from, to int64,
) (io.ReadCloser, error) {
	opts := minio.GetObjectOptions{}

	err := opts.SetRange(from, to)
	if err != nil {
		return nil, err
	}

	return c.client.GetObject(ctx, bucket, key, opts)
}
