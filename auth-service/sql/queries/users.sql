-- name: CreateUser :one
INSERT INTO users (
    email,
    password_hash,
    full_name,
    phone_number,
    role,
    company_id
) VALUES (
    $1, $2, $3, $4, $5, $6
) RETURNING *;

-- name: GetUserByEmail :one
SELECT * FROM users
WHERE email = $1 LIMIT 1;

-- name: GetUserByID :one
SELECT * FROM users
WHERE id = $1 LIMIT 1;

-- name: UpdateUser :one
UPDATE users
SET
    full_name = COALESCE(sqlc.narg('full_name'), full_name),
    phone_number = COALESCE(sqlc.narg('phone_number'), phone_number),
    role = COALESCE(sqlc.narg('role'), role),
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1
RETURNING *;

-- name: DeleteUser :exec
DELETE FROM users
WHERE id = $1;

-- name: SetEmailVerified :one
UPDATE users
SET email_verified = $2, updated_at = CURRENT_TIMESTAMP
WHERE id = $1
RETURNING *;

-- name: CreateVerificationCode :one
INSERT INTO verification_codes (
    user_id,
    code_hash,
    expires_at
) VALUES (
    $1, $2, $3
) RETURNING *;

-- name: GetLatestActiveVerificationCode :one
SELECT * FROM verification_codes
WHERE user_id = $1 AND used_at IS NULL
ORDER BY created_at DESC
LIMIT 1;

-- name: IncrementVerificationAttempts :one
UPDATE verification_codes
SET attempts = attempts + 1
WHERE id = $1
RETURNING *;

-- name: MarkVerificationCodeUsed :one
UPDATE verification_codes
SET used_at = CURRENT_TIMESTAMP
WHERE id = $1
RETURNING *;

-- name: InvalidateUserVerificationCodes :exec
UPDATE verification_codes
SET used_at = CURRENT_TIMESTAMP
WHERE user_id = $1 AND used_at IS NULL;
