-- +goose Up

-- Whether the version without metadata of what an item plays is in the cache:
-- the video repackaged without its container's tags, which hold the place it
-- was shot and the phone. NULL until someone who may not have the original
-- asks for it: a visitor of a public link, or a user who is not the owner.
-- no_space: the cache had no room for it when it was asked for; the next
-- request tries again.
ALTER TABLE photos
    ADD COLUMN clean_video text CHECK (clean_video IN ('ready', 'failed', 'no_space')),
    -- The size of the stored version, and when it was last played, so that the
    -- versions played longest ago make room when the cache reaches its limit.
    ADD COLUMN clean_size bigint,
    ADD COLUMN clean_used_at timestamptz;

CREATE INDEX photos_clean_used ON photos (clean_used_at) WHERE clean_video = 'ready';

-- +goose Down
DROP INDEX photos_clean_used;
ALTER TABLE photos DROP COLUMN clean_video, DROP COLUMN clean_size, DROP COLUMN clean_used_at;
