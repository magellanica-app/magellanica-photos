-- +goose Up

-- A file that went from its library folder and came back is a new photo, even if its photo was
-- deleted permanently. Those that came back before this are known and would stay out: have the next
-- scan look at them as files that are back.
UPDATE photo_files f SET missing_since = now()
FROM photos p
WHERE p.id = f.photo_id AND p.purged_at IS NOT NULL AND f.state = 'source' AND f.missing_since IS NULL
  AND EXISTS (SELECT 1 FROM library_file_events e
              WHERE e.folder_id = f.folder_id AND e.path = f.path AND e.event = 'returned' AND e.occurred_at > p.purged_at);

-- Those back under another name are known as copies of the deleted photo.
DELETE FROM photo_files d
USING photos p, photo_files f
WHERE p.id = d.photo_id AND p.purged_at IS NOT NULL AND d.state = 'duplicate'
  AND f.photo_id = p.id AND f.state = 'source' AND f.missing_since < d.created_at;

-- +goose Down
SELECT 1;
