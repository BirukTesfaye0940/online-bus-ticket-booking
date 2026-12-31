-- name: CreateBooking :one
INSERT INTO bookings (
    user_id, schedule_id, company_id, seat_number, status, price, passenger_name, passenger_phone, proxy_booked_by, group_id
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10
) RETURNING *;

-- name: GetBooking :one
SELECT * FROM bookings
WHERE id = $1 LIMIT 1;

-- name: GetBookingsByGroupID :many
SELECT * FROM bookings
WHERE group_id = $1
ORDER BY seat_number ASC;

-- name: UpdateBookingStatus :one
UPDATE bookings 
SET status = $2, updated_at = CURRENT_TIMESTAMP
WHERE id = $1 RETURNING *;

-- name: ConfirmBooking :one
UPDATE bookings
SET status = 'CONFIRMED', updated_at = CURRENT_TIMESTAMP
WHERE id = $1 AND status = 'PENDING'
RETURNING *;

-- name: CancelBooking :one
UPDATE bookings
SET status = 'CANCELLED', updated_at = CURRENT_TIMESTAMP
WHERE id = $1 AND status IN ('PENDING', 'CONFIRMED')
RETURNING *;

-- name: ExpireStalePendingBookings :many
UPDATE bookings
SET status = 'EXPIRED', updated_at = CURRENT_TIMESTAMP
WHERE status = 'PENDING'
  AND created_at < NOW() - (sqlc.arg('older_than_seconds')::BIGINT * INTERVAL '1 second')
RETURNING *;

-- name: BoardPassenger :one
UPDATE bookings
SET status = 'BOARDED', boarded_at = CURRENT_TIMESTAMP, boarded_by = $2, updated_at = CURRENT_TIMESTAMP
WHERE id = $1 AND status = 'CONFIRMED'
RETURNING *;

-- name: ListUserBookings :many
SELECT * FROM bookings
WHERE user_id = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: GetBoardingManifest :many
SELECT * FROM bookings
WHERE schedule_id = $1
ORDER BY seat_number ASC;

-- name: ListTakenSeats :many
SELECT seat_number FROM bookings
WHERE schedule_id = $1 AND status IN ('PENDING', 'CONFIRMED', 'BOARDED')
ORDER BY seat_number ASC;

-- name: GetGlobalMetrics :one
SELECT 
    COALESCE(SUM(price), 0)::DECIMAL as total_revenue,
    COUNT(*)::INT as total_bookings,
    COUNT(*) FILTER (WHERE status = 'CONFIRMED' OR status = 'BOARDED')::INT as confirmed_bookings,
    COUNT(*) FILTER (WHERE status = 'BOARDED')::INT as boarded_passengers
FROM bookings;

-- name: GetCompanyMetrics :one
SELECT 
    COALESCE(SUM(price), 0)::DECIMAL as total_revenue,
    COUNT(*)::INT as total_bookings,
    COUNT(*) FILTER (WHERE status = 'CONFIRMED' OR status = 'BOARDED')::INT as confirmed_bookings,
    COUNT(*) FILTER (WHERE status = 'BOARDED')::INT as boarded_passengers
FROM bookings
WHERE company_id = $1;
