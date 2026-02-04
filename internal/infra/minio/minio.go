package minio

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"umix/pkg/secret"
)

type Config struct {
	Endpoint  string
	AccessKey secret.Secret
	SecretKey secret.Secret
	UseSSL    bool
}

var bucketsToCreate = []string{
	"media",
}

func NewMinioClient(
	ctx context.Context,
	log *slog.Logger,
	cfg Config,
) (*minio.Client, error) {
	client, err := minio.New(
		cfg.Endpoint,
		&minio.Options{
			Creds: credentials.NewStaticV4(
				cfg.AccessKey.UnsafeString(),
				cfg.SecretKey.UnsafeString(),
				"",
			),
			Secure: cfg.UseSSL,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create MinIO client: %w", err)
	}

	for _, bucket := range bucketsToCreate {
		exists, err := client.BucketExists(ctx, bucket)
		if err != nil {
			return nil, fmt.Errorf(
				"failed to check bucket \"%s\" existence: %w",
				bucket,
				err,
			)
		}

		if !exists {
			err = client.MakeBucket(
				ctx,
				bucket,
				minio.MakeBucketOptions{},
			)
			if err != nil {
				return nil, fmt.Errorf(
					"failed to create bucket %s: %w",
					bucket,
					err,
				)
			}

			log.InfoContext(
				ctx,
				"bucket created",
				slog.String("bucket", bucket),
			)
		}
	}

	return client, nil
}
