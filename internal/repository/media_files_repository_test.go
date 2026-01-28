package repository_test

import (
	"context"
	"time"

	"github.com/google/uuid"

	"umix/internal/repository"
)

func (suite *PGRepositoryTestSuite) TestMediaFilesRepository_FetchForCleanup_NoRows() {
	repo := repository.NewMediaFilesRepository(suite.pgPool)

	media, err := repo.FetchForCleanup(
		context.Background(),
		repository.FetchForCleanupParams{
			CreatedBefore: time.Now(),
			Status:        repository.MediaFileStatusUploading,
			LastID:        uuid.Nil,
			Limit:         0,
		},
	)

	suite.NoError(err)
	suite.Len(media, 0)
}
