DROP INDEX IF EXISTS idx_schedules_company_id;
ALTER TABLE schedules DROP COLUMN IF EXISTS company_id;
