-- name: HasLibraryFolder :one
SELECT EXISTS (SELECT 1 FROM library_folders WHERE owner_id = @owner_id);

-- Makes the edits of one owner commit in the order of their ids. Take it last in a transaction,
-- right before the insert: whoever holds it waits for no other lock.
-- name: LockFolderEdits :exec
SELECT pg_advisory_xact_lock(hashtextextended(format('folder_edits/%s', @owner_id::bigint), 0));

-- The tags and the description of the given photos of one owner.
-- name: ListPhotoWords :many
SELECT p.id, p.description,
       ARRAY(SELECT t.name FROM photo_tags pt JOIN tags t ON t.id = pt.tag_id
             WHERE pt.photo_id = p.id AND t.owner_id = p.owner_id ORDER BY lower(t.name))::text[] AS tags
FROM photos p
WHERE p.id = ANY (@ids::bigint[]) AND p.owner_id = @owner_id AND p.purged_at IS NULL
ORDER BY p.id;

-- name: ListTaggedPhotoIDs :many
SELECT pt.photo_id
FROM photo_tags pt JOIN tags t ON t.id = pt.tag_id
WHERE t.id = @tag_id AND t.owner_id = @owner_id;

-- Records edits, given as arrays of the same length, for the photo of each and the originals
-- and RAW files hidden under it, those that are read from a library folder.
-- name: AddFolderEdits :exec
WITH RECURSIVE files AS (
    SELECT DISTINCT u.id AS edited_id, u.id AS photo_id FROM unnest(@photo_ids::bigint[]) AS u (id)
    UNION
    SELECT f.edited_id, l.hidden_id
    FROM photo_links l JOIN files f ON l.shown_id = f.photo_id
    WHERE l.kind <> 'live'
),
edits AS (
    SELECT generate_subscripts(@photo_ids::bigint[], 1) AS number, unnest(@photo_ids::bigint[]) AS photo_id,
           unnest(@kinds::text[]) AS kind, unnest(@values::text[]) AS value, unnest(@previous::text[]) AS previous
)
INSERT INTO folder_edits (owner_id, photo_id, kind, value, previous)
SELECT p.owner_id, p.id, e.kind, e.value, CASE WHEN e.kind = 'description' THEN e.previous END
FROM edits e
JOIN files f ON f.edited_id = e.photo_id
JOIN photos p ON p.id = f.photo_id AND p.owner_id = @owner_id
WHERE EXISTS (SELECT 1 FROM photo_files s WHERE s.photo_id = p.id AND s.state = 'source')
ORDER BY e.number, p.id;

-- Records that photos were deleted for good while their files stayed in a library folder. Their
-- earlier edits go with DeletePhotoMemberships.
-- name: AddFolderDeletions :exec
INSERT INTO folder_edits (owner_id, photo_id, kind)
SELECT p.owner_id, p.id, 'deleted'
FROM photos p
WHERE p.id = ANY (@ids::bigint[])
  AND EXISTS (SELECT 1 FROM photo_files s WHERE s.photo_id = p.id AND s.state = 'source')
ORDER BY p.id;
