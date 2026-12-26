-- +goose Up
ALTER TABLE import_files DROP CONSTRAINT import_files_state_check;
ALTER TABLE import_files ADD CHECK (state IN ('pending', 'changing', 'failed', 'unsupported'));

CREATE INDEX import_files_pending_idx ON import_files (run_id, path) WHERE state = 'pending';

-- +goose Down
DROP INDEX import_files_pending_idx;
DELETE FROM import_files WHERE state = 'unsupported';
ALTER TABLE import_files DROP CONSTRAINT import_files_state_check;
ALTER TABLE import_files ADD CHECK (state IN ('pending', 'changing', 'failed'));
