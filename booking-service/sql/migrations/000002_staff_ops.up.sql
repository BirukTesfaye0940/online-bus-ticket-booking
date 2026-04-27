-- +migrate Up
ALTER TABLE bookings ADD COLUMN passenger_name VARCHAR(255);
ALTER TABLE bookings ADD COLUMN passenger_phone VARCHAR(20);
ALTER TABLE bookings ADD COLUMN proxy_booked_by UUID;
ALTER TABLE bookings ADD COLUMN boarded_at TIMESTAMP WITH TIME ZONE;
ALTER TABLE bookings ADD COLUMN boarded_by UUID;

-- +migrate Down
ALTER TABLE bookings DROP COLUMN passenger_name;
ALTER TABLE bookings DROP COLUMN passenger_phone;
ALTER TABLE bookings DROP COLUMN proxy_booked_by;
ALTER TABLE bookings DROP COLUMN boarded_at;
ALTER TABLE bookings DROP COLUMN boarded_by;
