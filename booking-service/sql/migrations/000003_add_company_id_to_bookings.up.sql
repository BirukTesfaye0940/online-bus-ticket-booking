-- +migrate Up
ALTER TABLE bookings ADD COLUMN company_id UUID;

-- +migrate Down
ALTER TABLE bookings DROP COLUMN company_id;
