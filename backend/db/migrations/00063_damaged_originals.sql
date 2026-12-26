-- +goose Up
-- When verify-originals read the stored original and found other content than the photo's.
-- The next copy of the file that comes in replaces it.
ALTER TABLE photos ADD COLUMN damaged_at timestamptz;

-- +goose Down
ALTER TABLE photos DROP COLUMN damaged_at;
