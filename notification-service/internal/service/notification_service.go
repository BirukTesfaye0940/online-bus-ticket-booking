package service

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/biruk/bus-ticket/notification-service/internal/domain"
	"github.com/biruk/bus-ticket/notification-service/internal/provider"
	"github.com/biruk/bus-ticket/notification-service/internal/queue"
	"github.com/biruk/bus-ticket/notification-service/internal/templates"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type BookingStatusChecker interface {
	GetBookingStatus(ctx context.Context, bookingID string) (string, error)
}

type EnqueueInput struct {
	UserID         string
	BookingID      string
	Channel        domain.Channel
	Type           domain.NotificationType
	Recipient      string
	IdempotencyKey string
	Metadata       map[string]string
	SensitiveCode  string
	DepartureTime  string // RFC3339 for DEPARTURE_REMINDER
}

type EnqueueResult struct {
	Accepted       bool
	NotificationID string
	ScheduledCount int32
}

type ReminderSlot struct {
	Offset time.Duration
	SendAt time.Time
}

type NotificationService struct {
	repo            domain.NotificationRepository
	queue           queue.QueueClient
	emailSender     provider.EmailSender
	smsSender       provider.SMSSender
	pushSender      provider.PushSender
	bookingChecker  BookingStatusChecker
	reminderOffsets []time.Duration
	now             func() time.Time
	logger          *zap.Logger
}

func NewNotificationService(
	repo domain.NotificationRepository,
	q queue.QueueClient,
	emailSender provider.EmailSender,
	smsSender provider.SMSSender,
	pushSender provider.PushSender,
	bookingChecker BookingStatusChecker,
	reminderOffsets []time.Duration,
	logger *zap.Logger,
) *NotificationService {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &NotificationService{
		repo:            repo,
		queue:           q,
		emailSender:     emailSender,
		smsSender:       smsSender,
		pushSender:      pushSender,
		bookingChecker:  bookingChecker,
		reminderOffsets: reminderOffsets,
		now:             time.Now,
		logger:          logger,
	}
}

// ComputeReminderSchedule returns only reminders whose send time is strictly in the future.
func ComputeReminderSchedule(departureTime, now time.Time, offsets []time.Duration) []ReminderSlot {
	slots := make([]ReminderSlot, 0, len(offsets))
	for _, offset := range offsets {
		if offset <= 0 {
			continue
		}
		sendAt := departureTime.Add(-offset)
		if sendAt.After(now) {
			slots = append(slots, ReminderSlot{
				Offset: offset,
				SendAt: sendAt,
			})
		}
	}
	return slots
}

func (s *NotificationService) EnqueueNotification(ctx context.Context, in EnqueueInput) (EnqueueResult, error) {
	if in.Recipient == "" {
		return EnqueueResult{}, fmt.Errorf("recipient is required")
	}
	if in.Channel == "" {
		return EnqueueResult{}, fmt.Errorf("channel is required")
	}
	if in.Type == "" {
		return EnqueueResult{}, fmt.Errorf("notification type is required")
	}

	if in.Type == domain.TypeDepartureReminder {
		return s.enqueueReminders(ctx, in)
	}

	if in.Type == domain.TypeEmailVerification && in.SensitiveCode == "" {
		return EnqueueResult{}, fmt.Errorf("sensitive_code is required for EMAIL_VERIFICATION")
	}

	idemKey := in.IdempotencyKey
	if idemKey == "" {
		idemKey = uuid.NewString()
	}

	safeMeta := domain.SanitizeMetadata(in.Metadata)
	record, err := s.repo.CreateNotification(ctx, &domain.Notification{
		UserID:         in.UserID,
		BookingID:      in.BookingID,
		Channel:        in.Channel,
		Type:           in.Type,
		Recipient:      in.Recipient,
		Metadata:       safeMeta,
		Status:         domain.StatusQueued,
		IdempotencyKey: idemKey,
	})
	if err != nil {
		if errors.Is(err, domain.ErrDuplicateNotification) {
			existing, getErr := s.repo.GetNotificationByIdempotencyKey(ctx, idemKey)
			if getErr == nil {
				return EnqueueResult{Accepted: true, NotificationID: existing.ID}, nil
			}
			return EnqueueResult{Accepted: true}, nil
		}
		return EnqueueResult{}, err
	}

	taskID, err := s.queue.EnqueueImmediate(ctx, queue.NotificationPayload{
		NotificationID: record.ID,
		BookingID:      in.BookingID,
		Channel:        in.Channel,
		Type:           in.Type,
		Recipient:      in.Recipient,
		Metadata:       safeMeta,
		SensitiveCode:  in.SensitiveCode,
	}, record.ID)
	if err != nil {
		errMsg := err.Error()
		_, _ = s.repo.UpdateNotificationStatus(ctx, record.ID, domain.StatusFailed, nil, nil, &errMsg, nil)
		return EnqueueResult{}, err
	}

	if _, err := s.repo.SetNotificationTaskID(ctx, record.ID, taskID); err != nil {
		s.logger.Warn("failed storing task id on notification", zap.String("notification_id", record.ID), zap.Error(err))
	}

	return EnqueueResult{
		Accepted:       true,
		NotificationID: record.ID,
		ScheduledCount: 1,
	}, nil
}

func (s *NotificationService) enqueueReminders(ctx context.Context, in EnqueueInput) (EnqueueResult, error) {
	if in.DepartureTime == "" {
		return EnqueueResult{}, fmt.Errorf("departure_time is required for DEPARTURE_REMINDER")
	}
	depTime, err := time.Parse(time.RFC3339, in.DepartureTime)
	if err != nil {
		return EnqueueResult{}, fmt.Errorf("invalid departure_time (expected RFC3339): %w", err)
	}

	slots := ComputeReminderSchedule(depTime, s.now(), s.reminderOffsets)
	if len(slots) == 0 {
		return EnqueueResult{Accepted: true, ScheduledCount: 0}, nil
	}

	baseKey := in.IdempotencyKey
	if baseKey == "" {
		if in.BookingID != "" {
			baseKey = "reminder:" + in.BookingID + ":" + string(in.Channel)
		} else {
			baseKey = "reminder:" + uuid.NewString()
		}
	}

	var scheduled int32
	var lastID string
	for _, slot := range slots {
		meta := domain.SanitizeMetadata(in.Metadata)
		metaCopy := make(map[string]string, len(meta)+1)
		maps.Copy(metaCopy, meta)
		metaCopy["reminder_window"] = slot.Offset.String()

		sendAt := slot.SendAt
		idemKey := fmt.Sprintf("%s:%s", baseKey, slot.Offset.String())
		record, err := s.repo.CreateNotification(ctx, &domain.Notification{
			UserID:         in.UserID,
			BookingID:      in.BookingID,
			Channel:        in.Channel,
			Type:           domain.TypeDepartureReminder,
			Recipient:      in.Recipient,
			Metadata:       metaCopy,
			Status:         domain.StatusScheduled,
			IdempotencyKey: idemKey,
			ScheduledAt:    &sendAt,
		})
		if err != nil {
			if errors.Is(err, domain.ErrDuplicateNotification) {
				continue
			}
			return EnqueueResult{}, err
		}

		taskID, err := s.queue.EnqueueScheduled(ctx, queue.NotificationPayload{
			NotificationID: record.ID,
			BookingID:      in.BookingID,
			Channel:        in.Channel,
			Type:           domain.TypeDepartureReminder,
			Recipient:      in.Recipient,
			Metadata:       metaCopy,
		}, sendAt, record.ID)
		if err != nil {
			errMsg := err.Error()
			_, _ = s.repo.UpdateNotificationStatus(ctx, record.ID, domain.StatusFailed, nil, nil, &errMsg, nil)
			return EnqueueResult{}, err
		}

		if _, err := s.repo.SetNotificationTaskID(ctx, record.ID, taskID); err != nil {
			s.logger.Warn("failed storing reminder task id", zap.String("notification_id", record.ID), zap.Error(err))
		}
		lastID = record.ID
		scheduled++
	}

	return EnqueueResult{
		Accepted:       true,
		NotificationID: lastID,
		ScheduledCount: scheduled,
	}, nil
}

func (s *NotificationService) CancelBookingReminders(ctx context.Context, bookingID string) (int32, error) {
	if bookingID == "" {
		return 0, fmt.Errorf("booking_id is required")
	}
	cancelled, err := s.repo.CancelBookingReminders(ctx, bookingID)
	if err != nil {
		return 0, err
	}

	for _, n := range cancelled {
		if n.ExternalTaskID != "" {
			if err := s.queue.DeleteScheduled(ctx, n.ExternalTaskID); err != nil {
				s.logger.Warn("failed deleting cancelled reminder task",
					zap.String("notification_id", n.ID),
					zap.String("task_id", n.ExternalTaskID),
					zap.Error(err),
				)
			}
		}
	}
	return int32(len(cancelled)), nil
}

func (s *NotificationService) ProcessTask(ctx context.Context, payload queue.NotificationPayload, retryCount int32, isFinalAttempt bool) error {
	// Verify booking is still CONFIRMED before sending any departure reminder.
	if payload.Type == domain.TypeDepartureReminder && payload.BookingID != "" {
		if s.bookingChecker == nil {
			return fmt.Errorf("booking status checker is not configured")
		}
		status, err := s.bookingChecker.GetBookingStatus(ctx, payload.BookingID)
		if err != nil {
			s.recordFailure(ctx, payload.NotificationID, retryCount, isFinalAttempt, err)
			return err
		}
		if status != "CONFIRMED" {
			reason := "skipped: booking status is " + status
			_, _ = s.repo.UpdateNotificationStatus(ctx, payload.NotificationID, domain.StatusCancelled, nil, &retryCount, &reason, nil)
			return nil
		}
	}

	rendered, err := templates.Render(payload.Type, payload.Metadata, payload.SensitiveCode)
	if err != nil {
		s.recordFailure(ctx, payload.NotificationID, retryCount, true, err)
		return err
	}

	var sendErr error
	switch payload.Channel {
	case domain.ChannelEmail:
		sendErr = s.emailSender.Send(ctx, provider.EmailMessage{
			To:        payload.Recipient,
			Subject:   rendered.Subject,
			TextBody:  rendered.TextBody,
			HTMLBody:  rendered.HTMLBody,
			Sensitive: rendered.Sensitive,
		})
	case domain.ChannelSMS:
		sendErr = s.smsSender.Send(ctx, provider.SMSMessage{
			To:        payload.Recipient,
			Body:      rendered.SMSBody,
			Sensitive: rendered.Sensitive,
		})
	case domain.ChannelPush:
		sendErr = s.pushSender.Send(ctx, provider.PushMessage{
			To:    payload.Recipient,
			Title: rendered.PushTitle,
			Body:  rendered.PushBody,
			Data:  domain.SanitizeMetadata(payload.Metadata),
		})
	default:
		sendErr = fmt.Errorf("unsupported channel: %s", payload.Channel)
		isFinalAttempt = true
	}

	if sendErr != nil {
		s.recordFailure(ctx, payload.NotificationID, retryCount, isFinalAttempt, sendErr)
		return sendErr
	}

	now := s.now()
	_, err = s.repo.UpdateNotificationStatus(ctx, payload.NotificationID, domain.StatusSent, &now, &retryCount, nil, nil)
	if err != nil {
		s.logger.Warn("failed marking notification SENT", zap.String("notification_id", payload.NotificationID), zap.Error(err))
	}
	return nil
}

func (s *NotificationService) ListUserNotifications(ctx context.Context, userID string, limit, offset int32) ([]*domain.Notification, error) {
	if userID == "" {
		return nil, fmt.Errorf("user_id is required")
	}
	limit, offset = normalizePagination(limit, offset)
	return s.repo.ListUserNotifications(ctx, userID, limit, offset)
}

func (s *NotificationService) ListFailedNotifications(ctx context.Context, limit, offset int32) ([]*domain.Notification, error) {
	limit, offset = normalizePagination(limit, offset)
	return s.repo.ListFailedNotifications(ctx, limit, offset)
}

func (s *NotificationService) RetryNotification(ctx context.Context, notificationID string) (*domain.Notification, error) {
	if notificationID == "" {
		return nil, fmt.Errorf("notification_id is required")
	}

	n, err := s.repo.GetNotificationByID(ctx, notificationID)
	if err != nil {
		return nil, err
	}
	if n.Status != domain.StatusFailed {
		return nil, fmt.Errorf("%w: status is %s", domain.ErrNotificationNotRetryable, n.Status)
	}
	if n.Type == domain.TypeEmailVerification {
		return nil, fmt.Errorf("%w: verification codes are not stored; request a resend instead", domain.ErrNotificationNotRetryable)
	}

	emptyErr := ""
	safeMeta := domain.SanitizeMetadata(n.Metadata)
	retryTaskID := fmt.Sprintf("%s:retry:%d:%d", n.ID, n.RetryCount+1, s.now().UnixNano())
	taskID, err := s.queue.EnqueueImmediate(ctx, queue.NotificationPayload{
		NotificationID: n.ID,
		BookingID:      n.BookingID,
		Channel:        n.Channel,
		Type:           n.Type,
		Recipient:      n.Recipient,
		Metadata:       safeMeta,
	}, retryTaskID)
	if err != nil {
		return nil, err
	}

	updated, err := s.repo.UpdateNotificationStatus(ctx, n.ID, domain.StatusQueued, nil, nil, &emptyErr, &taskID)
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func normalizePagination(limit, offset int32) (int32, int32) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

func (s *NotificationService) recordFailure(ctx context.Context, notificationID string, retryCount int32, isFinal bool, err error) {
	if notificationID == "" {
		return
	}
	nextStatus := domain.StatusQueued
	if isFinal {
		nextStatus = domain.StatusFailed
	}
	msg := err.Error()
	attempts := retryCount + 1
	_, _ = s.repo.UpdateNotificationStatus(ctx, notificationID, nextStatus, nil, &attempts, &msg, nil)
}
