ALTER TABLE schedules ADD COLUMN IF NOT EXISTS company_id UUID;
UPDATE schedules s
SET company_id = b.company_id
FROM buses b
WHERE s.bus_id = b.id AND s.company_id IS NULL;
CREATE INDEX IF NOT EXISTS idx_schedules_company_id ON schedules(company_id);
