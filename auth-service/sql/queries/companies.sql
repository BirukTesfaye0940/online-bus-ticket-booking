-- name: CreateCompany :one
INSERT INTO companies (
    name,
    code,
    status
) VALUES (
    $1, $2, $3
) RETURNING *;

-- name: GetCompanyByID :one
SELECT * FROM companies
WHERE id = $1 LIMIT 1;

-- name: ListCompanies :many
SELECT * FROM companies
ORDER BY created_at DESC;

-- name: ListStaffByCompany :many
SELECT * FROM users
WHERE role = 'ROLE_STAFF' AND company_id = $1
ORDER BY created_at DESC;

-- name: ListAllStaff :many
SELECT * FROM users
WHERE role = 'ROLE_STAFF'
ORDER BY created_at DESC;

-- name: ListOperators :many
SELECT * FROM users
WHERE role = 'ROLE_BUS_WORKER_ADMIN'
ORDER BY created_at DESC;
