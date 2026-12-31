-- What an export reads: one user's own photos outside the trash, with what only the database
-- knows about them. Photos that failed to process are included, as their originals are there.
-- A RAW whose file is gone is left out: its JPEG is what the user kept.
-- name: ExportPhotos :many
SELECT p.id, p.sha256, p.mime, p.size, p.original_name, p.source_path, p.taken_at, p.exif,
       p.latitude, p.longitude, p.description, p.rotation,
       EXISTS (SELECT 1 FROM photo_favorites f WHERE f.photo_id = p.id AND f.user_id = p.owner_id) AS favorite,
       EXISTS (SELECT 1 FROM photo_archive a WHERE a.photo_id = p.id AND a.user_id = p.owner_id) AS archived,
       ARRAY(SELECT t.name FROM photo_tags pt JOIN tags t ON t.id = pt.tag_id
             WHERE pt.photo_id = p.id AND t.owner_id = p.owner_id ORDER BY lower(t.name))::text[] AS tags,
       coalesce(l.shown_id, 0)::bigint AS shown_id, coalesce(l.kind, '')::text AS link_kind
FROM photos p
LEFT JOIN photo_links l ON l.hidden_id = p.id
WHERE p.owner_id = @owner_id AND p.id > @after AND p.deleted_at IS NULL AND p.purged_at IS NULL
  AND (l.kind IS DISTINCT FROM 'raw' OR NOT EXISTS (SELECT 1 FROM photo_files f
                                     WHERE f.photo_id = l.hidden_id AND f.state = 'source' AND f.missing_since IS NOT NULL))
ORDER BY p.id LIMIT 500;

-- name: ExportAlbums :many
SELECT id, name, visibility, created_at FROM albums WHERE owner_id = @owner_id ORDER BY id;

-- Everything in a user's albums, with the photos other users added, which the export only counts.
-- name: ExportAlbumPhotos :many
SELECT ap.album_id, ap.photo_id, (p.owner_id = a.owner_id)::boolean AS own
FROM album_photos ap
JOIN albums a ON a.id = ap.album_id
JOIN photos p ON p.id = ap.photo_id
WHERE a.owner_id = @owner_id AND p.deleted_at IS NULL AND p.purged_at IS NULL
ORDER BY ap.album_id, ap.photo_id;
