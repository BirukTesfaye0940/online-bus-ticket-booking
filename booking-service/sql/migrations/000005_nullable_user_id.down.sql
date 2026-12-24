-- +migrate Down
ALTER TABLE bookings ALTER COLUMN user_id SET NOT NULL;
