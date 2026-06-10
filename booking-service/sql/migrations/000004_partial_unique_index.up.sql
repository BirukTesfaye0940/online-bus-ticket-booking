-- +migrate Up
ALTER TABLE bookings DROP CONSTRAINT bookings_schedule_id_seat_number_key;

CREATE UNIQUE INDEX idx_unique_active_seat ON bookings (schedule_id, seat_number) 
WHERE status IN ('PENDING', 'CONFIRMED', 'BOARDED');

-- +migrate Down
DROP INDEX idx_unique_active_seat;

ALTER TABLE bookings ADD CONSTRAINT bookings_schedule_id_seat_number_key UNIQUE (schedule_id, seat_number);
