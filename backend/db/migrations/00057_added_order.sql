-- +goose Up
CREATE INDEX photos_added_idx ON photos (owner_id, created_at DESC, id DESC) WHERE deleted_at IS NULL;
CREATE INDEX photos_all_added_idx ON photos (created_at DESC, id DESC) WHERE deleted_at IS NULL;

-- +goose Down
DROP INDEX photos_all_added_idx;
DROP INDEX photos_added_idx;
