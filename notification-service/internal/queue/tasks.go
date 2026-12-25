package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/biruk/bus-ticket/notification-service/internal/domain"
	"github.com/hibiken/asynq"
)

const (
	TaskSendNotification  = "notification:send"
	TaskDepartureReminder = "notification:departure_reminder"
	DefaultQueue          = "default"
	DefaultMaxRetry       = 5
)

// NotificationPayload is serialized into Redis/asynq.
// SensitiveCode is carried only for immediate in-flight delivery and must never be written to Postgres.
type NotificationPayload struct {
	NotificationID string                  `json:"notification_id"`
	BookingID      string                  `json:"booking_id,omitempty"`
	Channel        domain.Channel          `json:"channel"`
	Type           domain.NotificationType `json:"type"`
	Recipient      string                  `json:"recipient"`
	Metadata       map[string]string       `json:"metadata,omitempty"`
	SensitiveCode  string                  `json:"sensitive_code,omitempty"`
}

type QueueClient interface {
	EnqueueImmediate(ctx context.Context, payload NotificationPayload, taskID string) (string, error)
	EnqueueScheduled(ctx context.Context, payload NotificationPayload, processAt time.Time, taskID string) (string, error)
	DeleteScheduled(ctx context.Context, taskID string) error
}

type AsynqQueueClient struct {
	client    *asynq.Client
	inspector *asynq.Inspector
}

func NewAsynqQueueClient(redisAddr string) *AsynqQueueClient {
	opt := asynq.RedisClientOpt{Addr: redisAddr}
	return &AsynqQueueClient{
		client:    asynq.NewClient(opt),
		inspector: asynq.NewInspector(opt),
	}
}

func (q *AsynqQueueClient) Close() error {
	_ = q.inspector.Close()
	return q.client.Close()
}

func (q *AsynqQueueClient) EnqueueImmediate(ctx context.Context, payload NotificationPayload, taskID string) (string, error) {
	task, err := newTask(TaskSendNotification, payload)
	if err != nil {
		return "", err
	}
	opts := []asynq.Option{
		asynq.Queue(DefaultQueue),
		asynq.MaxRetry(DefaultMaxRetry),
	}
	if taskID != "" {
		opts = append(opts, asynq.TaskID(taskID))
	}
	info, err := q.client.EnqueueContext(ctx, task, opts...)
	if err != nil {
		return "", fmt.Errorf("failed enqueueing immediate task: %w", err)
	}
	return info.ID, nil
}

func (q *AsynqQueueClient) EnqueueScheduled(ctx context.Context, payload NotificationPayload, processAt time.Time, taskID string) (string, error) {
	taskType := TaskSendNotification
	if payload.Type == domain.TypeDepartureReminder {
		taskType = TaskDepartureReminder
	}
	task, err := newTask(taskType, payload)
	if err != nil {
		return "", err
	}
	opts := []asynq.Option{
		asynq.Queue(DefaultQueue),
		asynq.MaxRetry(DefaultMaxRetry),
		asynq.ProcessAt(processAt),
	}
	if taskID != "" {
		opts = append(opts, asynq.TaskID(taskID))
	}
	info, err := q.client.EnqueueContext(ctx, task, opts...)
	if err != nil {
		return "", fmt.Errorf("failed enqueueing scheduled task: %w", err)
	}
	return info.ID, nil
}

func (q *AsynqQueueClient) DeleteScheduled(ctx context.Context, taskID string) error {
	if taskID == "" {
		return nil
	}
	if err := q.inspector.DeleteTask(DefaultQueue, taskID); err != nil {
		if errors.Is(err, asynq.ErrTaskNotFound) || errors.Is(err, asynq.ErrQueueNotFound) {
			return nil
		}
		return fmt.Errorf("failed deleting scheduled task %s: %w", taskID, err)
	}
	return nil
}

func newTask(taskType string, payload NotificationPayload) (*asynq.Task, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return asynq.NewTask(taskType, body), nil
}
