-- +goose Up

-- What a scan last did with a file and when, for the page's list of the latest files. NULL for a
-- file that is as it was added, at created_at.
ALTER TABLE photo_files
    ADD COLUMN event    text CHECK (event IN ('added', 'changed', 'moved', 'returned')),
    ADD COLUMN event_at timestamptz;

-- When a scan of a library folder read the XMP file; NULL if an import did, or if it was before this
-- was noted.
ALTER TABLE photo_sidecars ADD COLUMN read_at timestamptz;

-- +goose Down
ALTER TABLE photo_sidecars DROP COLUMN read_at;
ALTER TABLE photo_files DROP COLUMN event_at, DROP COLUMN event;
