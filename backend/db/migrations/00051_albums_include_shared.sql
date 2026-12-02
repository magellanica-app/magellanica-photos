-- +goose Up
-- Whether the albums page shows other users' albums next to the user's own.
ALTER TABLE users ADD COLUMN albums_include_shared boolean NOT NULL DEFAULT true;

-- +goose Down
ALTER TABLE users DROP COLUMN albums_include_shared;
