-- name: CreateTransaction :one
INSERT INTO transactions (
    booking_id, user_id, amount, stripe_intent_id, status
) VALUES (
    $1, $2, $3, $4, $5
) RETURNING *;

-- name: GetTransactionByBookingID :one
SELECT * FROM transactions
WHERE booking_id = $1
ORDER BY created_at DESC
LIMIT 1;

-- name: GetTransactionByIntent :one
SELECT * FROM transactions
WHERE stripe_intent_id = $1
LIMIT 1;

-- name: UpdateTransactionStatusByIntent :one
UPDATE transactions 
SET status = $2, updated_at = CURRENT_TIMESTAMP
WHERE stripe_intent_id = $1 RETURNING *;
