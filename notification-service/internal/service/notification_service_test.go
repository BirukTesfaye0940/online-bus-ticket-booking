package service

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/biruk/bus-ticket/notification-service/internal/domain"
	"github.com/biruk/bus-ticket/notification-service/internal/provider"
	"github.com/biruk/bus-ticket/notification-service/internal/queue"
	"go.uber.org/zap"
)

type fakeNotifRepo struct {
	byID       map[string]*domain.Notification
	byIdemKey  map[string]*domain.Notification
	nextID     int
	lastStatus map[string]domain.Status
}

func newFakeNotifRepo() *fakeNotifRepo {
	return &fakeNotifRepo{
		byID:       map[string]*domain.Notification{},
		byIdemKey:  map[string]*domain.Notification{},
		lastStatus: map[string]domain.Status{},
	}
}

func (f *fakeNotifRepo) CreateNotification(ctx context.Context, n *domain.Notification) (*domain.Notification, error) {
	if _, exists := f.byIdemKey[n.IdempotencyKey]; exists {
		return nil, domain.ErrDuplicateNotification
	}
	f.nextID++
	cp := *n
	cp.ID = fmt.Sprintf("n-%d", f.nextID)
	cp.Metadata = domain.SanitizeMetadata(n.Metadata)
	f.byID[cp.ID] = &cp
	f.byIdemKey[cp.IdempotencyKey] = &cp
	return &cp, nil
}

func (f *fakeNotifRepo) GetNotificationByID(ctx context.Context, id string) (*domain.Notification, error) {
	n, ok := f.byID[id]
	if !ok {
		return nil, domain.ErrNotificationNotFound
	}
	return n, nil
}

func (f *fakeNotifRepo) GetNotificationByIdempotencyKey(ctx context.Context, key string) (*domain.Notification, error) {
	n, ok := f.byIdemKey[key]
	if !ok {
		return nil, domain.ErrNotificationNotFound
	}
	return n, nil
}

func (f *fakeNotifRepo) UpdateNotificationStatus(ctx context.Context, id string, st domain.Status, sentAt *time.Time, retryCount *int32, lastError *string, externalTaskID *string) (*domain.Notification, error) {
	n, ok := f.byID[id]
	if !ok {
		return nil, domain.ErrNotificationNotFound
	}
	n.Status = st
	n.SentAt = sentAt
	if retryCount != nil {
		n.RetryCount = *retryCount
	}
	if lastError != nil {
		n.LastError = *lastError
	}
	if externalTaskID != nil {
		n.ExternalTaskID = *externalTaskID
	}
	f.lastStatus[id] = st
	return n, nil
}

func (f *fakeNotifRepo) SetNotificationTaskID(ctx context.Context, id, taskID string) (*domain.Notification, error) {
	n, ok := f.byID[id]
	if !ok {
		return nil, domain.ErrNotificationNotFound
	}
	n.ExternalTaskID = taskID
	return n, nil
}

func (f *fakeNotifRepo) ListPendingBookingReminders(ctx context.Context, bookingID string) ([]*domain.Notification, error) {
	return nil, nil
}

func (f *fakeNotifRepo) CancelBookingReminders(ctx context.Context, bookingID string) ([]*domain.Notification, error) {
	var cancelled []*domain.Notification
	for _, n := range f.byID {
		if n.BookingID == bookingID && n.Type == domain.TypeDepartureReminder && (n.Status == domain.StatusQueued || n.Status == domain.StatusScheduled) {
			n.Status = domain.StatusCancelled
			cancelled = append(cancelled, n)
		}
	}
	return cancelled, nil
}

func (f *fakeNotifRepo) ListUserNotifications(ctx context.Context, userID string, limit, offset int32) ([]*domain.Notification, error) {
	var out []*domain.Notification
	for _, n := range f.byID {
		if n.UserID == userID {
			out = append(out, n)
		}
	}
	return out, nil
}

func (f *fakeNotifRepo) ListFailedNotifications(ctx context.Context, limit, offset int32) ([]*domain.Notification, error) {
	var out []*domain.Notification
	for _, n := range f.byID {
		if n.Status == domain.StatusFailed {
			out = append(out, n)
		}
	}
	return out, nil
}

type fakeQueueClient struct {
	immediate []queue.NotificationPayload
	scheduled []struct {
		payload   queue.NotificationPayload
		processAt time.Time
		taskID    string
	}
	deleted []string
}

func (f *fakeQueueClient) EnqueueImmediate(ctx context.Context, payload queue.NotificationPayload, taskID string) (string, error) {
	f.immediate = append(f.immediate, payload)
	return "task-" + taskID, nil
}

func (f *fakeQueueClient) EnqueueScheduled(ctx context.Context, payload queue.NotificationPayload, processAt time.Time, taskID string) (string, error) {
	f.scheduled = append(f.scheduled, struct {
		payload   queue.NotificationPayload
		processAt time.Time
		taskID    string
	}{payload: payload, processAt: processAt, taskID: taskID})
	return "task-" + taskID, nil
}

func (f *fakeQueueClient) DeleteScheduled(ctx context.Context, taskID string) error {
	f.deleted = append(f.deleted, taskID)
	return nil
}

type fakeEmailSender struct {
	sent []provider.EmailMessage
	err  error
}

func (f *fakeEmailSender) Send(ctx context.Context, msg provider.EmailMessage) error {
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, msg)
	return nil
}

type fakeSMSSender struct {
	sent []provider.SMSMessage
}

func (f *fakeSMSSender) Send(ctx context.Context, msg provider.SMSMessage) error {
	f.sent = append(f.sent, msg)
	return nil
}

type fakePushSender struct {
	sent []provider.PushMessage
}

func (f *fakePushSender) Send(ctx context.Context, msg provider.PushMessage) error {
	f.sent = append(f.sent, msg)
	return nil
}

type fakeBookingChecker struct {
	status string
	err    error
}

func (f *fakeBookingChecker) GetBookingStatus(ctx context.Context, bookingID string) (string, error) {
	return f.status, f.err
}

func TestComputeReminderSchedule_SkipsPastOffsets(t *testing.T) {
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	dep := now.Add(3 * time.Hour) // ticket bought 3 hours before departure

	slots := ComputeReminderSchedule(dep, now, []time.Duration{24 * time.Hour, time.Hour})
	if len(slots) != 1 {
		t.Fatalf("expected only 1h reminder to be scheduled, got %d (%+v)", len(slots), slots)
	}
	if slots[0].Offset != time.Hour {
		t.Fatalf("expected offset 1h, got %v", slots[0].Offset)
	}
	if !slots[0].SendAt.Equal(now.Add(2 * time.Hour)) {
		t.Fatalf("expected sendAt %v, got %v", now.Add(2*time.Hour), slots[0].SendAt)
	}
}

func TestEnqueueNotification_RedactsVerificationCodeFromHistory(t *testing.T) {
	repo := newFakeNotifRepo()
	q := &fakeQueueClient{}
	svc := NewNotificationService(repo, q, &fakeEmailSender{}, &fakeSMSSender{}, &fakePushSender{}, &fakeBookingChecker{status: "CONFIRMED"}, []time.Duration{24 * time.Hour, time.Hour}, zap.NewNop())

	res, err := svc.EnqueueNotification(context.Background(), EnqueueInput{
		UserID:         "u-1",
		Channel:        domain.ChannelEmail,
		Type:           domain.TypeEmailVerification,
		Recipient:      "user@example.com",
		IdempotencyKey: "verify:u-1:1",
		Metadata:       map[string]string{"passenger_name": "Yonas", "code": "999999"},
		SensitiveCode:  "123456",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.Accepted || res.NotificationID == "" {
		t.Fatalf("unexpected result: %+v", res)
	}

	stored := repo.byID[res.NotificationID]
	if _, exists := stored.Metadata["code"]; exists {
		t.Fatalf("expected verification code to be stripped from stored metadata, got %v", stored.Metadata)
	}
	if len(q.immediate) != 1 || q.immediate[0].SensitiveCode != "123456" {
		t.Fatalf("expected queued task to carry sensitive code in flight, got %+v", q.immediate)
	}
}

func TestEnqueueAndCancelReminders(t *testing.T) {
	repo := newFakeNotifRepo()
	q := &fakeQueueClient{}
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	svc := NewNotificationService(repo, q, &fakeEmailSender{}, &fakeSMSSender{}, &fakePushSender{}, &fakeBookingChecker{status: "CONFIRMED"}, []time.Duration{24 * time.Hour, time.Hour}, zap.NewNop())
	svc.now = func() time.Time { return now }

	res, err := svc.EnqueueNotification(context.Background(), EnqueueInput{
		BookingID:     "b-1",
		Channel:       domain.ChannelSMS,
		Type:          domain.TypeDepartureReminder,
		Recipient:     "+251911000000",
		DepartureTime: now.Add(48 * time.Hour).Format(time.RFC3339),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.ScheduledCount != 2 || len(q.scheduled) != 2 {
		t.Fatalf("expected 2 scheduled reminders, got res=%+v scheduled=%d", res, len(q.scheduled))
	}

	cancelled, err := svc.CancelBookingReminders(context.Background(), "b-1")
	if err != nil {
		t.Fatalf("unexpected cancel error: %v", err)
	}
	if cancelled != 2 || len(q.deleted) != 2 {
		t.Fatalf("expected 2 reminders cancelled and deleted from asynq, got cancelled=%d deleted=%v", cancelled, q.deleted)
	}
}

func TestProcessTask_ReminderChecksBookingStatus(t *testing.T) {
	t.Run("skips sending when booking is no longer CONFIRMED", func(t *testing.T) {
		repo := newFakeNotifRepo()
		n, _ := repo.CreateNotification(context.Background(), &domain.Notification{
			BookingID:      "b-1",
			Channel:        domain.ChannelEmail,
			Type:           domain.TypeDepartureReminder,
			Recipient:      "user@example.com",
			Status:         domain.StatusScheduled,
			IdempotencyKey: "rem-1",
		})
		email := &fakeEmailSender{}
		svc := NewNotificationService(repo, &fakeQueueClient{}, email, &fakeSMSSender{}, &fakePushSender{}, &fakeBookingChecker{status: "CANCELLED"}, nil, zap.NewNop())

		err := svc.ProcessTask(context.Background(), queue.NotificationPayload{
			NotificationID: n.ID,
			BookingID:      "b-1",
			Channel:        domain.ChannelEmail,
			Type:           domain.TypeDepartureReminder,
			Recipient:      "user@example.com",
		}, 0, false)
		if err != nil {
			t.Fatalf("expected nil error when skipping cancelled booking, got %v", err)
		}
		if len(email.sent) != 0 {
			t.Fatal("expected email not to be sent for cancelled booking")
		}
		if repo.lastStatus[n.ID] != domain.StatusCancelled {
			t.Fatalf("expected status CANCELLED, got %s", repo.lastStatus[n.ID])
		}
	})

	t.Run("sends when booking is CONFIRMED and marks SENT", func(t *testing.T) {
		repo := newFakeNotifRepo()
		n, _ := repo.CreateNotification(context.Background(), &domain.Notification{
			BookingID:      "b-2",
			Channel:        domain.ChannelEmail,
			Type:           domain.TypeDepartureReminder,
			Recipient:      "user@example.com",
			Status:         domain.StatusScheduled,
			IdempotencyKey: "rem-2",
		})
		email := &fakeEmailSender{}
		svc := NewNotificationService(repo, &fakeQueueClient{}, email, &fakeSMSSender{}, &fakePushSender{}, &fakeBookingChecker{status: "CONFIRMED"}, nil, zap.NewNop())

		err := svc.ProcessTask(context.Background(), queue.NotificationPayload{
			NotificationID: n.ID,
			BookingID:      "b-2",
			Channel:        domain.ChannelEmail,
			Type:           domain.TypeDepartureReminder,
			Recipient:      "user@example.com",
			Metadata:       map[string]string{"reminder_window": "1h", "route": "Addis -> Bahir Dar"},
		}, 0, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(email.sent) != 1 || repo.lastStatus[n.ID] != domain.StatusSent {
			t.Fatalf("expected 1 sent email and status SENT, got sent=%d status=%s", len(email.sent), repo.lastStatus[n.ID])
		}
	})

	t.Run("records FAILED only on final retry attempt", func(t *testing.T) {
		repo := newFakeNotifRepo()
		n, _ := repo.CreateNotification(context.Background(), &domain.Notification{
			Channel:        domain.ChannelEmail,
			Type:           domain.TypeWelcome,
			Recipient:      "user@example.com",
			Status:         domain.StatusQueued,
			IdempotencyKey: "wel-1",
		})
		email := &fakeEmailSender{err: errors.New("smtp timeout")}
		svc := NewNotificationService(repo, &fakeQueueClient{}, email, &fakeSMSSender{}, &fakePushSender{}, &fakeBookingChecker{status: "CONFIRMED"}, nil, zap.NewNop())

		_ = svc.ProcessTask(context.Background(), queue.NotificationPayload{
			NotificationID: n.ID,
			Channel:        domain.ChannelEmail,
			Type:           domain.TypeWelcome,
			Recipient:      "user@example.com",
		}, 0, false)
		if repo.lastStatus[n.ID] != domain.StatusQueued {
			t.Fatalf("expected status to stay QUEUED before final attempt, got %s", repo.lastStatus[n.ID])
		}

		_ = svc.ProcessTask(context.Background(), queue.NotificationPayload{
			NotificationID: n.ID,
			Channel:        domain.ChannelEmail,
			Type:           domain.TypeWelcome,
			Recipient:      "user@example.com",
		}, 5, true)
		if repo.lastStatus[n.ID] != domain.StatusFailed {
			t.Fatalf("expected status FAILED on final attempt, got %s", repo.lastStatus[n.ID])
		}
	})
}

func TestHistoryAndRetryNotification(t *testing.T) {
	repo := newFakeNotifRepo()
	q := &fakeQueueClient{}
	svc := NewNotificationService(repo, q, &fakeEmailSender{}, &fakeSMSSender{}, &fakePushSender{}, &fakeBookingChecker{status: "CONFIRMED"}, nil, zap.NewNop())

	failedReceipt, _ := repo.CreateNotification(context.Background(), &domain.Notification{
		UserID:         "u-1",
		BookingID:      "b-1",
		Channel:        domain.ChannelEmail,
		Type:           domain.TypeBookingConfirmed,
		Recipient:      "y@example.com",
		Metadata:       map[string]string{"seat_number": "A1"},
		Status:         domain.StatusFailed,
		IdempotencyKey: "k-1",
		RetryCount:     5,
	})
	failedVerify, _ := repo.CreateNotification(context.Background(), &domain.Notification{
		UserID:         "u-1",
		Channel:        domain.ChannelEmail,
		Type:           domain.TypeEmailVerification,
		Recipient:      "y@example.com",
		Metadata:       map[string]string{"passenger_name": "Yonas", "code": "123456"},
		Status:         domain.StatusFailed,
		IdempotencyKey: "k-2",
	})
	sentMsg, _ := repo.CreateNotification(context.Background(), &domain.Notification{
		UserID:         "u-2",
		Channel:        domain.ChannelEmail,
		Type:           domain.TypeWelcome,
		Recipient:      "other@example.com",
		Status:         domain.StatusSent,
		IdempotencyKey: "k-3",
	})

	// ListUserNotifications scopes by user and contains no verification codes.
	mine, err := svc.ListUserNotifications(context.Background(), "u-1", 0, 0)
	if err != nil || len(mine) != 2 {
		t.Fatalf("expected 2 notifications for u-1, got %d err=%v", len(mine), err)
	}
	for _, n := range mine {
		if _, leaked := n.Metadata["code"]; leaked {
			t.Fatalf("verification code leaked into history: %+v", n.Metadata)
		}
	}

	// ListFailedNotifications returns only FAILED rows.
	failed, err := svc.ListFailedNotifications(context.Background(), 0, 0)
	if err != nil || len(failed) != 2 {
		t.Fatalf("expected 2 failed notifications, got %d err=%v", len(failed), err)
	}

	// Retrying FAILED receipt succeeds and re-enqueues.
	retried, err := svc.RetryNotification(context.Background(), failedReceipt.ID)
	if err != nil || retried.Status != domain.StatusQueued || len(q.immediate) != 1 {
		t.Fatalf("expected retry to re-queue receipt: retried=%+v queued=%d err=%v", retried, len(q.immediate), err)
	}

	// Retrying EMAIL_VERIFICATION is rejected because codes are not stored.
	if _, err := svc.RetryNotification(context.Background(), failedVerify.ID); !errors.Is(err, domain.ErrNotificationNotRetryable) {
		t.Fatalf("expected ErrNotificationNotRetryable for verification email, got %v", err)
	}

	// Retrying SENT notification is rejected.
	if _, err := svc.RetryNotification(context.Background(), sentMsg.ID); !errors.Is(err, domain.ErrNotificationNotRetryable) {
		t.Fatalf("expected ErrNotificationNotRetryable for sent message, got %v", err)
	}

	// Missing notification returns ErrNotificationNotFound.
	if _, err := svc.RetryNotification(context.Background(), "missing"); !errors.Is(err, domain.ErrNotificationNotFound) {
		t.Fatalf("expected ErrNotificationNotFound, got %v", err)
	}
}
