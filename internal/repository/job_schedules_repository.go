package repository

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/valkey-io/valkey-go"
)

var ErrJobScheduleNotFound = errors.New("job schedule not found")

type JobSchedulesRepository struct {
	valkeyClient valkey.Client
}

func NewJobSchedulesRepository(
	valkeyClient valkey.Client,
) *JobSchedulesRepository {
	return &JobSchedulesRepository{
		valkeyClient: valkeyClient,
	}
}

const jobSchedulesPrefix = "job_schedules:"

func (j JobSchedulesRepository) GetLastRun(
	ctx context.Context,
	scheduleKey string,
) (time.Time, error) {
	lastRun, err := j.valkeyClient.Do(
		ctx,
		j.valkeyClient.B().
			Get().
			Key(jobSchedulesPrefix+scheduleKey).
			Build(),
	).AsInt64()
	if err != nil {
		if valkey.IsValkeyNil(err) {
			return time.Time{}, ErrJobScheduleNotFound
		}

		return time.Time{}, err
	}

	// Store with seconds precision,
	// it should be enough for the current use cases.
	return time.Unix(lastRun, 0), nil
}

func (j JobSchedulesRepository) SetLastRun(
	ctx context.Context,
	scheduleKey string,
	lastRun time.Time,
	ttl time.Duration,
) error {
	return j.valkeyClient.Do(
		ctx,
		j.valkeyClient.B().
			Set().
			Key(jobSchedulesPrefix+scheduleKey).
			Value(strconv.FormatInt(lastRun.Unix(), 10)).
			Ex(ttl).
			Build(),
	).Error()
}
