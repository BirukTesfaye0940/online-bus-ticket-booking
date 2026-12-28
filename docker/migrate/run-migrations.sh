#!/bin/sh
set -eu

DB_HOST="${POSTGRES_HOST:-postgres}"
DB_PORT="${POSTGRES_PORT:-5432}"
DB_USER="${POSTGRES_USER:-postgres}"
DB_PASSWORD="${POSTGRES_PASSWORD:-postgres}"

run_migration() {
  service="$1"
  db="$2"
  echo "--> Running migrations for ${service} (${db})"
  migrate \
    -path "/migrations/${service}" \
    -database "postgres://${DB_USER}:${DB_PASSWORD}@${DB_HOST}:${DB_PORT}/${db}?sslmode=disable" \
    up
}

run_migration auth-service bus_auth_db
run_migration fleet-service bus_fleet_db
run_migration booking-service bus_booking_db
run_migration payment-service bus_payment_db
run_migration notification-service bus_notification_db

echo "--> All migrations complete."
