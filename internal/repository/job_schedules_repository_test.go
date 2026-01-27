package repository_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	valkeyMock "github.com/valkey-io/valkey-go/mock"
	"go.uber.org/mock/gomock"

	"umix/internal/repository"
)

const testJobScheduleKey = "test.job:*/2 * * * *"

func TestJobSchedulesRepository_GetLastRun_OK(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	ctx := context.Background()
	client := valkeyMock.NewClient(ctrl)
	repo := repository.NewJobSchedulesRepository(client)
	lastRun := time.Now().Add(-10 * time.Minute)

	client.EXPECT().
		Do(
			ctx,
			valkeyMock.Match("GET", repository.JobSchedulesPrefix+testJobScheduleKey),
		).
		Return(valkeyMock.Result(
			valkeyMock.ValkeyInt64(lastRun.Unix()),
		))

	lastRunFromRepo, err := repo.GetLastRun(ctx, testJobScheduleKey)

	require.NoError(t, err)
	assert.Equal(t, lastRun.Unix(), lastRunFromRepo.Unix())
}

func TestJobSchedulesRepository_GetLastRun_NotFound(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	ctx := context.Background()
	client := valkeyMock.NewClient(ctrl)
	repo := repository.NewJobSchedulesRepository(client)

	client.EXPECT().
		Do(
			ctx,
			valkeyMock.Match("GET", repository.JobSchedulesPrefix+testJobScheduleKey),
		).
		Return(valkeyMock.Result(valkeyMock.ValkeyNil()))

	_, err := repo.GetLastRun(ctx, testJobScheduleKey)

	require.ErrorIs(t, err, repository.ErrJobScheduleNotFound)
}

func TestJobSchedulesRepository_SetLastRun_OK(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	ctx := context.Background()
	client := valkeyMock.NewClient(ctrl)
	repo := repository.NewJobSchedulesRepository(client)
	lastRun := time.Now()

	ttl := time.Minute * 60

	client.EXPECT().
		Do(
			ctx,
			valkeyMock.Match(
				"SET",
				repository.JobSchedulesPrefix+testJobScheduleKey,
				fmt.Sprintf("%d", lastRun.Unix()),
				"EX",
				fmt.Sprintf("%.0f", ttl.Seconds()),
			),
		).
		Return(valkeyMock.Result(valkeyMock.ValkeyInt64(lastRun.Unix())))

	err := repo.SetLastRun(ctx, testJobScheduleKey, lastRun, ttl)

	require.NoError(t, err)
}
