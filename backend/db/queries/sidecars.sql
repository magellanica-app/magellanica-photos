-- The photos read from a library folder with what is known of their sidecars.
-- name: ListFolderSidecars :many
SELECT f.path AS photo_path, p.id AS photo_id, s.path AS sidecar_path, s.size, s.mtime
FROM photo_files f
JOIN photos p ON p.id = f.photo_id
LEFT JOIN photo_sidecars s ON s.photo_id = p.id
WHERE f.folder_id = @folder_id AND f.state = 'source' AND p.purged_at IS NULL
ORDER BY f.path;

-- Holds back the processing of a photo while its sidecar or its own keywords are applied: a photo that became ready in
-- between would take neither the date nor the place.
-- name: LockPhotoForSidecar :exec
SELECT id FROM photos WHERE id = @id FOR UPDATE;

-- name: GetPhotoSidecar :one
SELECT * FROM photo_sidecars WHERE photo_id = @photo_id;

-- name: SavePhotoSidecar :one
INSERT INTO photo_sidecars (photo_id, path, size, mtime, tags, description, taken_at, latitude, longitude)
VALUES (@photo_id, @path, @size, @mtime, @tags::text[], clean_description(@description::text),
        sqlc.narg(taken_at), sqlc.narg(latitude), sqlc.narg(longitude))
ON CONFLICT (photo_id) DO UPDATE
SET path = excluded.path, size = excluded.size, mtime = excluded.mtime, tags = excluded.tags,
    description = excluded.description, taken_at = excluded.taken_at,
    latitude = excluded.latitude, longitude = excluded.longitude
RETURNING *;

-- name: CreateTags :exec
INSERT INTO tags (owner_id, name)
SELECT @owner_id::bigint, unnest(@names::text[])
ON CONFLICT (owner_id, lower(name)) DO NOTHING;

-- Tags a photo, and the one it is hidden under, from its files.
-- name: AddSidecarTags :exec
INSERT INTO photo_tags (tag_id, photo_id)
SELECT DISTINCT t.id, target.id
FROM tags t
CROSS JOIN (VALUES (@photo_id::bigint), (photo_top(@photo_id::bigint))) AS target (id)
WHERE t.owner_id = @owner_id
  AND lower(t.name) IN (SELECT lower(name) FROM unnest(@names::text[]) AS name)
ON CONFLICT DO NOTHING;

-- Takes the tags that left the files of a photo off it and the one it is hidden under, whoever
-- added them. A tag stays where a RAW hidden under that photo still holds it in its files. The
-- photo on top also keeps a tag its own files hold, unless it is the RAW that lost it: of a RAW
-- and the JPEG above it the RAW decides.
-- name: RemoveSidecarTags :exec
DELETE FROM photo_tags pt
USING tags t
WHERE t.id = pt.tag_id
  AND lower(t.name) IN (SELECT lower(name) FROM unnest(@names::text[]) AS name)
  AND pt.photo_id IN (@photo_id::bigint, photo_top(@photo_id::bigint))
  AND NOT EXISTS (
      SELECT 1
      FROM (
          SELECT l.hidden_id AS id FROM photo_links l
          WHERE l.kind = 'raw' AND l.hidden_id <> @photo_id::bigint AND photo_top(l.hidden_id) = pt.photo_id
          UNION ALL
          SELECT pt.photo_id
          WHERE pt.photo_id <> @photo_id::bigint
            AND NOT EXISTS (SELECT 1 FROM photo_links l WHERE l.hidden_id = @photo_id::bigint AND l.kind = 'raw')
      ) AS holder
      LEFT JOIN photo_sidecars s ON s.photo_id = holder.id
      LEFT JOIN photo_embedded b ON b.photo_id = holder.id
      -- The tags of the XMP file if it has any, else the embedded ones, as in jobs.JoinWords.
      CROSS JOIN unnest(CASE WHEN cardinality(s.tags) > 0 THEN s.tags ELSE b.tags END) AS held (name)
      WHERE lower(held.name) = lower(t.name)
  );

-- Gives a photo, and the one it is hidden under, the description that changed in its files, also
-- over one written in the application. Files that had none may be read for the first time, with a
-- description in the application from long before: that one stays unless it is in the journal of
-- edits, and so was written since the files are followed.
-- name: SetSidecarDescription :exec
UPDATE photos
SET description = @description, updated_at = now()
WHERE id IN (@photo_id::bigint, photo_top(@photo_id::bigint))
  AND purged_at IS NULL AND description <> @description
  AND (description = @previous OR @previous <> ''
       OR EXISTS (SELECT 1 FROM folder_edits e WHERE e.photo_id = photos.id AND e.kind = 'description'));

-- name: GetPhotoEmbedded :one
SELECT * FROM photo_embedded WHERE photo_id = @photo_id;

-- name: SavePhotoEmbedded :one
INSERT INTO photo_embedded (photo_id, tags, description)
VALUES (@photo_id, @tags::text[], clean_description(@description::text))
ON CONFLICT (photo_id) DO UPDATE SET tags = excluded.tags, description = excluded.description
RETURNING *;
