-- name: CreateBus :one
INSERT INTO buses (
    plate_number, operator_name, capacity, company_id
) VALUES (
    $1, $2, $3, $4
) RETURNING *;

-- name: GetBus :one
SELECT * FROM buses
WHERE id = $1 LIMIT 1;

-- name: ListBuses :many
SELECT * FROM buses
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: ListBusesByCompany :many
SELECT * FROM buses
WHERE company_id = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: CreateRoute :one
INSERT INTO routes (
    origin, destination, distance_km, estimated_duration_mins, company_id
) VALUES (
    $1, $2, $3, $4, $5
) RETURNING *;

-- name: GetRoute :one
SELECT * FROM routes
WHERE id = $1 LIMIT 1;

-- name: ListRoutes :many
SELECT * FROM routes
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: ListRoutesByCompany :many
SELECT * FROM routes
WHERE company_id = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: CreateSchedule :one
INSERT INTO schedules (
    route_id, bus_id, departure_time, arrival_time, price, status, company_id
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
) RETURNING *;

-- name: GetSchedule :one
SELECT s.id, s.route_id, s.bus_id, s.departure_time, s.arrival_time, s.price, s.status,
       COALESCE(s.company_id, b.company_id)::uuid AS company_id,
       b.operator_name,
       s.created_at, s.updated_at
FROM schedules s
JOIN buses b ON s.bus_id = b.id
WHERE s.id = $1 LIMIT 1;

-- name: ListSchedules :many
SELECT s.id, s.route_id, s.bus_id, s.departure_time, s.arrival_time, s.price, s.status,
       COALESCE(s.company_id, b.company_id)::uuid AS company_id,
       b.operator_name,
       s.created_at, s.updated_at
FROM schedules s
JOIN buses b ON s.bus_id = b.id
ORDER BY s.departure_time ASC
LIMIT $1 OFFSET $2;

-- name: ListSchedulesByCompany :many
SELECT s.id, s.route_id, s.bus_id, s.departure_time, s.arrival_time, s.price, s.status,
       COALESCE(s.company_id, b.company_id)::uuid AS company_id,
       b.operator_name,
       s.created_at, s.updated_at
FROM schedules s
JOIN buses b ON s.bus_id = b.id
WHERE COALESCE(s.company_id, b.company_id) = $1
ORDER BY s.departure_time ASC
LIMIT $2 OFFSET $3;

-- name: CreateSeatLayout :one
INSERT INTO seat_layouts (
    bus_id, seat_number, is_window, is_aisle
) VALUES (
    $1, $2, $3, $4
) RETURNING *;

-- name: ListBusSeats :many
SELECT * FROM seat_layouts
WHERE bus_id = $1;

-- name: GetGlobalFleetMetrics :one
SELECT 
    COUNT(DISTINCT id) FILTER (WHERE TRUE)::INT as total_buses,
    (SELECT COUNT(*) FROM routes)::INT as total_routes,
    (SELECT COUNT(*) FROM schedules WHERE status = 'SCHEDULED')::INT as active_schedules
FROM buses;

-- name: GetCompanyFleetMetrics :one
SELECT 
    (SELECT COUNT(*) FROM buses b2 WHERE b2.company_id = $1)::INT as total_buses,
    (SELECT COUNT(*) FROM routes r WHERE r.company_id = $1)::INT as total_routes,
    (SELECT COUNT(*) FROM schedules s JOIN buses b ON s.bus_id = b.id WHERE b.company_id = $1 AND s.status = 'SCHEDULED')::INT as active_schedules;
