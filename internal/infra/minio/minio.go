package minio

import (
	"context"
	"fmt"
	"log/slog"
	"reflect"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type Config struct {
	Endpoint  string
	AccessKey string
	SecretKey string
	UseSSL    bool
}

func (c Config) Equals(other Config) bool {
	return reflect.DeepEqual(c, other)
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
			Creds:  credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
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
