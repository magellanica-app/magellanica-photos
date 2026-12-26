-- +goose Up
-- The latest dump as the backup service reports it. A service from an older Compose file
-- reports only space, so dump_reported_at falls behind reported_at.
ALTER TABLE volume_reports
    ADD COLUMN last_dump_at timestamptz,
    ADD COLUMN last_dump_bytes bigint,
    ADD COLUMN dump_reported_at timestamptz;

-- +goose Down
ALTER TABLE volume_reports
    DROP COLUMN last_dump_at,
    DROP COLUMN last_dump_bytes,
    DROP COLUMN dump_reported_at;
