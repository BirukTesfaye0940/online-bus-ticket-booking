-- name: CreateNotification :one
INSERT INTO notifications (
    user_id,
    booking_id,
    channel,
    type,
    recipient,
    metadata,
    status,
    idempotency_key,
    external_task_id,
    scheduled_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10
)
ON CONFLICT (idempotency_key) DO NOTHING
RETURNING *;

-- name: GetNotificationByID :one
SELECT * FROM notifications
WHERE id = $1 LIMIT 1;

-- name: GetNotificationByIdempotencyKey :one
SELECT * FROM notifications
WHERE idempotency_key = $1 LIMIT 1;

-- name: UpdateNotificationStatus :one
UPDATE notifications
SET
    status = $2,
    sent_at = COALESCE(sqlc.narg('sent_at'), sent_at),
    retry_count = COALESCE(sqlc.narg('retry_count'), retry_count),
    last_error = COALESCE(sqlc.narg('last_error'), last_error),
    external_task_id = COALESCE(sqlc.narg('external_task_id'), external_task_id),
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1
RETURNING *;

-- name: SetNotificationTaskID :one
UPDATE notifications
SET external_task_id = $2, updated_at = CURRENT_TIMESTAMP
WHERE id = $1
RETURNING *;

-- name: ListPendingBookingReminders :many
SELECT * FROM notifications
WHERE booking_id = $1
  AND type = 'DEPARTURE_REMINDER'
  AND status IN ('QUEUED', 'SCHEDULED')
ORDER BY scheduled_at ASC;

-- name: CancelBookingReminders :many
UPDATE notifications
SET status = 'CANCELLED', updated_at = CURRENT_TIMESTAMP
WHERE booking_id = $1
  AND type = 'DEPARTURE_REMINDER'
  AND status IN ('QUEUED', 'SCHEDULED')
RETURNING *;

-- name: ListUserNotifications :many
SELECT * FROM notifications
WHERE user_id = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: ListFailedNotifications :many
SELECT * FROM notifications
WHERE status = 'FAILED'
ORDER BY updated_at DESC
LIMIT $1 OFFSET $2;
