DROP INDEX idx_unique_active_seat;

ALTER TABLE bookings ADD CONSTRAINT bookings_schedule_id_seat_number_key UNIQUE (schedule_id, seat_number);
