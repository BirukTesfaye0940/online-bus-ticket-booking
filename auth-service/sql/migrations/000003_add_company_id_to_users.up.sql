-- +migrate Up
ALTER TABLE users ADD COLUMN company_id UUID;

-- +migrate Down
ALTER TABLE users DROP COLUMN company_id;
