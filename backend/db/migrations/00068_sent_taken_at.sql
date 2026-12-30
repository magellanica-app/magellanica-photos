-- +goose Up
-- The time a phone says a photo or video was taken, sent with the upload. It
-- dates a file that carries no date of its own, such as a screenshot.
ALTER TABLE photos ADD COLUMN sent_taken_at timestamptz;

-- +goose Down
ALTER TABLE photos DROP COLUMN sent_taken_at;
