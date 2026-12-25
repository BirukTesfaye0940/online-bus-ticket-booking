package queue

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/hibiken/asynq"
	"go.uber.org/zap"
)

type TaskProcessor func(ctx context.Context, payload NotificationPayload, retryCount int32, isFinalAttempt bool) error

func NewServeMux(processor TaskProcessor, logger *zap.Logger) *asynq.ServeMux {
	mux := asynq.NewServeMux()
	handler := func(ctx context.Context, t *asynq.Task) error {
		var payload NotificationPayload
		if err := json.Unmarshal(t.Payload(), &payload); err != nil {
			logger.Error("failed decoding notification task payload", zap.String("type", t.Type()), zap.Error(err))
			return fmt.Errorf("invalid task payload: %w: %v", asynq.SkipRetry, err)
		}

		retryCount, _ := asynq.GetRetryCount(ctx)
		maxRetry, _ := asynq.GetMaxRetry(ctx)
		isFinal := retryCount >= maxRetry

		return processor(ctx, payload, int32(retryCount), isFinal)
	}

	mux.HandleFunc(TaskSendNotification, handler)
	mux.HandleFunc(TaskDepartureReminder, handler)
	return mux
}

func NewServer(redisAddr string, concurrency int, logger *zap.Logger) *asynq.Server {
	if concurrency <= 0 {
		concurrency = 10
	}
	return asynq.NewServer(
		asynq.RedisClientOpt{Addr: redisAddr},
		asynq.Config{
			Concurrency: concurrency,
			Queues: map[string]int{
				DefaultQueue: 1,
			},
			ErrorHandler: asynq.ErrorHandlerFunc(func(ctx context.Context, task *asynq.Task, err error) {
				logger.Error("asynq task failed", zap.String("task_type", task.Type()), zap.Error(err))
			}),
		},
	)
}
