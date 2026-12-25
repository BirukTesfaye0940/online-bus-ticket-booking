package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/biruk/bus-ticket/notification-service/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type notificationRepository struct {
	queries *Queries
}

func NewNotificationRepository(q *Queries) domain.NotificationRepository {
	return &notificationRepository{queries: q}
}

func (r *notificationRepository) CreateNotification(ctx context.Context, n *domain.Notification) (*domain.Notification, error) {
	metaBytes, err := json.Marshal(domain.SanitizeMetadata(n.Metadata))
	if err != nil {
		return nil, err
	}

	var scheduledAt pgtype.Timestamptz
	if n.ScheduledAt != nil {
		scheduledAt = pgtype.Timestamptz{Time: *n.ScheduledAt, Valid: true}
	}

	row, err := r.queries.CreateNotification(ctx, CreateNotificationParams{
		UserID:         stringToUUID(n.UserID),
		BookingID:      stringToUUID(n.BookingID),
		Channel:        string(n.Channel),
		Type:           string(n.Type),
		Recipient:      n.Recipient,
		Metadata:       metaBytes,
		Status:         string(n.Status),
		IdempotencyKey: n.IdempotencyKey,
		ExternalTaskID: pgtype.Text{String: n.ExternalTaskID, Valid: n.ExternalTaskID != ""},
		ScheduledAt:    scheduledAt,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrDuplicateNotification
		}
		return nil, err
	}

	return toDomainNotification(row), nil
}

func (r *notificationRepository) GetNotificationByID(ctx context.Context, id string) (*domain.Notification, error) {
	row, err := r.queries.GetNotificationByID(ctx, stringToUUID(id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotificationNotFound
		}
		return nil, err
	}
	return toDomainNotification(row), nil
}

func (r *notificationRepository) GetNotificationByIdempotencyKey(ctx context.Context, key string) (*domain.Notification, error) {
	row, err := r.queries.GetNotificationByIdempotencyKey(ctx, key)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotificationNotFound
		}
		return nil, err
	}
	return toDomainNotification(row), nil
}

func (r *notificationRepository) UpdateNotificationStatus(ctx context.Context, id string, status domain.Status, sentAt *time.Time, retryCount *int32, lastError *string, externalTaskID *string) (*domain.Notification, error) {
	params := UpdateNotificationStatusParams{
		ID:     stringToUUID(id),
		Status: string(status),
	}
	if sentAt != nil {
		params.SentAt = pgtype.Timestamptz{Time: *sentAt, Valid: true}
	}
	if retryCount != nil {
		params.RetryCount = pgtype.Int4{Int32: *retryCount, Valid: true}
	}
	if lastError != nil {
		params.LastError = pgtype.Text{String: *lastError, Valid: true}
	}
	if externalTaskID != nil {
		params.ExternalTaskID = pgtype.Text{String: *externalTaskID, Valid: true}
	}

	row, err := r.queries.UpdateNotificationStatus(ctx, params)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotificationNotFound
		}
		return nil, err
	}
	return toDomainNotification(row), nil
}

func (r *notificationRepository) SetNotificationTaskID(ctx context.Context, id, taskID string) (*domain.Notification, error) {
	row, err := r.queries.SetNotificationTaskID(ctx, SetNotificationTaskIDParams{
		ID:             stringToUUID(id),
		ExternalTaskID: pgtype.Text{String: taskID, Valid: taskID != ""},
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotificationNotFound
		}
		return nil, err
	}
	return toDomainNotification(row), nil
}

func (r *notificationRepository) ListPendingBookingReminders(ctx context.Context, bookingID string) ([]*domain.Notification, error) {
	rows, err := r.queries.ListPendingBookingReminders(ctx, stringToUUID(bookingID))
	if err != nil {
		return nil, err
	}
	res := make([]*domain.Notification, len(rows))
	for i, row := range rows {
		res[i] = toDomainNotification(row)
	}
	return res, nil
}

func (r *notificationRepository) CancelBookingReminders(ctx context.Context, bookingID string) ([]*domain.Notification, error) {
	rows, err := r.queries.CancelBookingReminders(ctx, stringToUUID(bookingID))
	if err != nil {
		return nil, err
	}
	res := make([]*domain.Notification, len(rows))
	for i, row := range rows {
		res[i] = toDomainNotification(row)
	}
	return res, nil
}

func (r *notificationRepository) ListUserNotifications(ctx context.Context, userID string, limit, offset int32) ([]*domain.Notification, error) {
	rows, err := r.queries.ListUserNotifications(ctx, ListUserNotificationsParams{
		UserID: stringToUUID(userID),
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		return nil, err
	}
	res := make([]*domain.Notification, len(rows))
	for i, row := range rows {
		res[i] = toDomainNotification(row)
	}
	return res, nil
}

func (r *notificationRepository) ListFailedNotifications(ctx context.Context, limit, offset int32) ([]*domain.Notification, error) {
	rows, err := r.queries.ListFailedNotifications(ctx, ListFailedNotificationsParams{
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		return nil, err
	}
	res := make([]*domain.Notification, len(rows))
	for i, row := range rows {
		res[i] = toDomainNotification(row)
	}
	return res, nil
}

func toDomainNotification(row Notification) *domain.Notification {
	meta := map[string]string{}
	if len(row.Metadata) > 0 {
		_ = json.Unmarshal(row.Metadata, &meta)
	}
	meta = domain.SanitizeMetadata(meta)

	var scheduledAt, sentAt *time.Time
	if row.ScheduledAt.Valid {
		t := row.ScheduledAt.Time
		scheduledAt = &t
	}
	if row.SentAt.Valid {
		t := row.SentAt.Time
		sentAt = &t
	}

	return &domain.Notification{
		ID:             uuidToString(row.ID),
		UserID:         uuidToString(row.UserID),
		BookingID:      uuidToString(row.BookingID),
		Channel:        domain.Channel(row.Channel),
		Type:           domain.NotificationType(row.Type),
		Recipient:      row.Recipient,
		Metadata:       meta,
		Status:         domain.Status(row.Status),
		IdempotencyKey: row.IdempotencyKey,
		ExternalTaskID: row.ExternalTaskID.String,
		ScheduledAt:    scheduledAt,
		SentAt:         sentAt,
		RetryCount:     row.RetryCount,
		LastError:      row.LastError.String,
		CreatedAt:      row.CreatedAt.Time,
		UpdatedAt:      row.UpdatedAt.Time,
	}
}

func uuidToString(id pgtype.UUID) string {
	if !id.Valid {
		return ""
	}
	return uuid.UUID(id.Bytes).String()
}

func stringToUUID(str string) pgtype.UUID {
	u, err := uuid.Parse(str)
	if err != nil {
		return pgtype.UUID{Valid: false}
	}
	return pgtype.UUID{Bytes: u, Valid: true}
}
