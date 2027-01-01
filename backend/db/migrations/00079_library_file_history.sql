-- +goose Up

-- What the scans found and did in a library folder, file by file, until an administrator clears it.
-- Paths are relative to the folder; from_path is where a moved file was. Nothing is decided by this
-- table, so that it can be emptied at any time.
CREATE TABLE library_file_events (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    folder_id   bigint NOT NULL REFERENCES library_folders (id) ON DELETE CASCADE,
    occurred_at timestamptz NOT NULL DEFAULT now(),
    path        text NOT NULL,
    from_path   text,
    event       text NOT NULL CHECK (event IN ('added', 'changed', 'moved', 'returned', 'missing', 'deleted', 'sidecar',
                                               'duplicate', 'unsupported', 'purged', 'failed', 'conflict')),
    detail      text
);
CREATE INDEX library_file_events_folder_idx ON library_file_events (folder_id, id);

-- What is known of the files there are, in the order of time, which is that of the ids.
INSERT INTO library_file_events (folder_id, occurred_at, path, event, detail)
SELECT folder_id, at, path, event, detail
FROM (
    SELECT f.folder_id, f.created_at AS at, f.path,
           CASE WHEN f.state = 'duplicate' AND p.purged_at IS NOT NULL THEN 'purged'
                WHEN f.state = 'source' THEN 'added' ELSE f.state END AS event,
           CASE WHEN f.state = 'failed' THEN f.detail END AS detail
    FROM photo_files f
    LEFT JOIN photos p ON p.id = f.photo_id
    WHERE NOT (f.state = 'duplicate' AND f.trashed_by_scan)
    UNION ALL
    SELECT folder_id, event_at, path, coalesce(problem, event), detail
    FROM photo_files WHERE event_at IS NOT NULL AND state = 'source' AND coalesce(problem, event) IS NOT NULL
    UNION ALL
    SELECT folder_id, missing_since, path, 'missing', NULL
    FROM photo_files WHERE missing_since IS NOT NULL AND state = 'source'
    UNION ALL
    SELECT f.folder_id, s.read_at, substr(s.path, length(d.path) + 2), 'sidecar', NULL
    FROM photo_sidecars s
    JOIN photo_files f ON f.photo_id = s.photo_id AND f.state = 'source'
    JOIN library_folders d ON d.id = f.folder_id
    WHERE s.read_at IS NOT NULL AND starts_with(s.path, d.path || '/')
) known
ORDER BY at, path;

-- The last event alone, which the history replaces.
ALTER TABLE photo_sidecars DROP COLUMN read_at;
ALTER TABLE photo_files DROP COLUMN event_at, DROP COLUMN event;

-- +goose Down
ALTER TABLE photo_files
    ADD COLUMN event    text CHECK (event IN ('added', 'changed', 'moved', 'returned')),
    ADD COLUMN event_at timestamptz;
ALTER TABLE photo_sidecars ADD COLUMN read_at timestamptz;
DROP TABLE library_file_events;
