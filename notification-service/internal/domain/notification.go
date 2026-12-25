package domain

import (
	"context"
	"errors"
	"strings"
	"time"
)

var (
	ErrNotificationNotFound     = errors.New("notification not found")
	ErrDuplicateNotification    = errors.New("duplicate notification")
	ErrNotificationNotRetryable = errors.New("notification cannot be retried")
)

type Channel string

const (
	ChannelEmail Channel = "EMAIL"
	ChannelSMS   Channel = "SMS"
	ChannelPush  Channel = "PUSH"
)

type NotificationType string

const (
	TypeEmailVerification NotificationType = "EMAIL_VERIFICATION"
	TypeWelcome           NotificationType = "WELCOME"
	TypeBookingConfirmed  NotificationType = "BOOKING_CONFIRMED"
	TypeBookingCancelled  NotificationType = "BOOKING_CANCELLED"
	TypeDepartureReminder NotificationType = "DEPARTURE_REMINDER"
)

type Status string

const (
	StatusQueued    Status = "QUEUED"
	StatusScheduled Status = "SCHEDULED"
	StatusSent      Status = "SENT"
	StatusFailed    Status = "FAILED"
	StatusCancelled Status = "CANCELLED"
)

type Notification struct {
	ID             string            `json:"id"`
	UserID         string            `json:"user_id,omitempty"`
	BookingID      string            `json:"booking_id,omitempty"`
	Channel        Channel           `json:"channel"`
	Type           NotificationType  `json:"type"`
	Recipient      string            `json:"recipient"`
	Metadata       map[string]string `json:"metadata"`
	Status         Status            `json:"status"`
	IdempotencyKey string            `json:"idempotency_key"`
	ExternalTaskID string            `json:"external_task_id,omitempty"`
	ScheduledAt    *time.Time        `json:"scheduled_at,omitempty"`
	SentAt         *time.Time        `json:"sent_at,omitempty"`
	RetryCount     int32             `json:"retry_count"`
	LastError      string            `json:"last_error,omitempty"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`
}

var sensitiveKeyFragments = []string{
	"code",
	"otp",
	"token",
	"password",
	"secret",
}

// SanitizeMetadata copies metadata and drops keys that could contain secrets or verification codes
// so they are never persisted to the notifications history table.
func SanitizeMetadata(metadata map[string]string) map[string]string {
	clean := make(map[string]string, len(metadata))
	for k, v := range metadata {
		lower := strings.ToLower(strings.TrimSpace(k))
		if isSensitiveKey(lower) {
			continue
		}
		clean[k] = v
	}
	return clean
}

func isSensitiveKey(lowerKey string) bool {
	for _, frag := range sensitiveKeyFragments {
		if strings.Contains(lowerKey, frag) {
			return true
		}
	}
	return false
}

type NotificationRepository interface {
	CreateNotification(ctx context.Context, n *Notification) (*Notification, error)
	GetNotificationByID(ctx context.Context, id string) (*Notification, error)
	GetNotificationByIdempotencyKey(ctx context.Context, key string) (*Notification, error)
	UpdateNotificationStatus(ctx context.Context, id string, status Status, sentAt *time.Time, retryCount *int32, lastError *string, externalTaskID *string) (*Notification, error)
	SetNotificationTaskID(ctx context.Context, id, taskID string) (*Notification, error)
	ListPendingBookingReminders(ctx context.Context, bookingID string) ([]*Notification, error)
	CancelBookingReminders(ctx context.Context, bookingID string) ([]*Notification, error)
	ListUserNotifications(ctx context.Context, userID string, limit, offset int32) ([]*Notification, error)
	ListFailedNotifications(ctx context.Context, limit, offset int32) ([]*Notification, error)
}
