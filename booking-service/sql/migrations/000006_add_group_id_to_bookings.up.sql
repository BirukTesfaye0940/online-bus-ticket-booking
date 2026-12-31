ALTER TABLE bookings ADD COLUMN IF NOT EXISTS group_id UUID;
CREATE INDEX IF NOT EXISTS idx_bookings_group_id ON bookings(group_id);
