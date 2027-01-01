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

-- The tags and descriptions that the photos of an owner's library folders show in the application
-- and that neither their files hold nor the journal knows: mostly those given before the journal
-- was there. A row is for one file, so an original or a RAW hidden under a photo gets what the
-- photo shows. What any file of such a group holds did not come from the application. Tags taken
-- off and descriptions cleared are left out, as they cannot be told from words never read.
-- name: ListUnrecordedWords :many
WITH RECURSIVE up AS (
    SELECT hidden_id AS id, shown_id AS top_id, 1 AS depth FROM photo_links WHERE kind <> 'live'
    UNION ALL
    SELECT up.id, l.shown_id, up.depth + 1
    FROM up JOIN photo_links l ON l.hidden_id = up.top_id
    WHERE l.kind <> 'live' AND up.depth < 16
),
tops AS (
    SELECT DISTINCT ON (id) id, top_id FROM up ORDER BY id, depth DESC
),
-- What the files say, as in jobs.JoinWords.
words AS MATERIALIZED (
    SELECT p.id, coalesce(tops.top_id, p.id) AS top_id,
           CASE WHEN cardinality(s.tags) > 0 THEN s.tags ELSE b.tags END AS tags,
           coalesce(nullif(s.description, ''), b.description, '') AS description
    FROM photos p
    LEFT JOIN tops ON tops.id = p.id
    LEFT JOIN photo_sidecars s ON s.photo_id = p.id
    LEFT JOIN photo_embedded b ON b.photo_id = p.id
    WHERE p.owner_id = @owner_id AND p.purged_at IS NULL
),
held AS MATERIALIZED (
    SELECT DISTINCT words.top_id, lower(name) AS name FROM words CROSS JOIN unnest(words.tags) AS name
),
files AS MATERIALIZED (
    SELECT words.id, words.top_id, words.description AS in_file, top.description
    FROM words JOIN photos top ON top.id = words.top_id
    WHERE top.deleted_at IS NULL AND top.purged_at IS NULL
      AND EXISTS (SELECT 1 FROM photo_files f WHERE f.photo_id = words.id AND f.state = 'source' AND f.missing_since IS NULL)
      AND NOT EXISTS (SELECT 1 FROM photo_links l WHERE l.hidden_id = words.id AND l.kind = 'live')
),
-- The last edit of each tag and of the description of each file.
last AS MATERIALIZED (
    SELECT DISTINCT ON (photo_id, kind = 'description', CASE WHEN kind <> 'description' THEN lower(value) END)
           photo_id, kind, value
    FROM folder_edits
    WHERE owner_id = @owner_id AND kind <> 'deleted'
    ORDER BY photo_id, kind = 'description', CASE WHEN kind <> 'description' THEN lower(value) END, id DESC
)
SELECT files.id::bigint AS photo_id, files.top_id::bigint AS top_id, 'tag_added'::text AS kind, t.name::text AS value, ''::text AS previous
FROM files
JOIN photo_tags pt ON pt.photo_id = files.top_id
JOIN tags t ON t.id = pt.tag_id AND t.owner_id = @owner_id
WHERE NOT EXISTS (SELECT 1 FROM held WHERE held.top_id = files.top_id AND held.name = lower(t.name))
  AND NOT EXISTS (SELECT 1 FROM last WHERE last.photo_id = files.id AND last.kind = 'tag_added' AND lower(last.value) = lower(t.name))
UNION ALL
SELECT files.id, files.top_id, 'description', files.description, files.in_file
FROM files
WHERE files.description <> ''
  AND NOT EXISTS (SELECT 1 FROM words WHERE words.top_id = files.top_id AND words.description = files.description)
  AND NOT EXISTS (SELECT 1 FROM last WHERE last.photo_id = files.id AND last.kind = 'description' AND last.value = files.description)
ORDER BY photo_id, kind, value;

-- Records edits for exactly the files named, given as arrays of the same length.
-- name: AddUnrecordedWords :exec
INSERT INTO folder_edits (owner_id, photo_id, kind, value, previous)
SELECT @owner_id::bigint, e.photo_id, e.kind, e.value, CASE WHEN e.kind = 'description' THEN e.previous END
FROM (
    SELECT generate_subscripts(@photo_ids::bigint[], 1) AS number, unnest(@photo_ids::bigint[]) AS photo_id,
           unnest(@kinds::text[]) AS kind, unnest(@values::text[]) AS value, unnest(@previous::text[]) AS previous
) AS e
ORDER BY e.number;
