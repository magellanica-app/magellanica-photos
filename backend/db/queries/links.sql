-- Edited copies an import recorded, with their originals, that may be linked:
-- both processed, of one owner, out of the trash and not purged, and neither
-- hidden under anything yet. One copy per original, the oldest. The caller
-- checks that both have the same EXIF date. With ids, only pairs that one of
-- them is in.
-- name: ListVersionCandidates :many
SELECT DISTINCT ON (m.original_id)
       m.photo_id AS edited_id, e.mime AS edited_mime, e.exif AS edited_exif,
       o.id AS original_id, o.mime AS original_mime, o.exif AS original_exif
FROM imported_metadata m
JOIN photos e ON e.id = m.photo_id
JOIN photos o ON o.id = m.original_id
WHERE e.owner_id = o.owner_id
  AND e.status = 'ready' AND o.status = 'ready'
  AND e.deleted_at IS NULL AND o.deleted_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM photo_links l WHERE l.hidden_id IN (e.id, o.id))
  AND (sqlc.narg(owner_id)::bigint IS NULL OR e.owner_id = sqlc.narg(owner_id)::bigint)
  AND (sqlc.narg(ids)::bigint[] IS NULL
       OR m.photo_id = ANY (sqlc.narg(ids)::bigint[]) OR m.original_id = ANY (sqlc.narg(ids)::bigint[]))
ORDER BY m.original_id, m.photo_id;

-- Find unambiguous pairs within the selected owners. The candidate name set
-- limits a per-photo lookup without masking other matches for that same name.
-- A RAW that could not be decoded is paired too: its JPEG is what there is to see.
-- name: ListRAWVersionCandidates :many
WITH eligible AS NOT MATERIALIZED (
    SELECT p.id, p.owner_id, p.mime, p.status, lower(regexp_replace(p.original_name, '\.[^.]+$', '')) AS stem,
           nullif(btrim(p.exif ->> 'DateTimeOriginal'), '') AS taken,
           rtrim(coalesce(p.exif ->> 'SubSecTimeOriginal', ''), '0') AS fraction,
           nullif(lower(btrim(p.exif ->> 'Make')), '') AS make,
           nullif(lower(btrim(p.exif ->> 'Model')), '') AS model
    FROM photos p
    WHERE p.mime IN ('image/jpeg', 'image/x-nikon-nef', 'image/x-nikon-nrw', 'image/x-canon-cr2',
                     'image/x-canon-cr3', 'image/x-sony-arw', 'image/x-adobe-dng', 'image/x-fuji-raf',
                     'image/x-olympus-orf', 'image/x-panasonic-rw2', 'image/x-pentax-pef', 'image/x-samsung-srw',
                     'image/x-phaseone-iiq')
      AND p.status IN ('ready', 'failed') AND p.deleted_at IS NULL
      AND (sqlc.narg(owner_id)::bigint IS NULL OR p.owner_id = sqlc.narg(owner_id)::bigint)
),
names AS (
    SELECT DISTINCT owner_id, stem FROM eligible
    WHERE sqlc.narg(ids)::bigint[] IS NULL OR id = ANY (sqlc.narg(ids)::bigint[])
),
pairs AS (
    SELECT r.id AS raw_id, j.id AS jpeg_id,
           count(*) OVER (PARTITION BY r.id) AS jpeg_matches,
           count(*) OVER (PARTITION BY j.id) AS raw_matches
    FROM names n
    JOIN eligible r ON r.owner_id = n.owner_id AND r.stem = n.stem
    JOIN eligible j ON j.owner_id = r.owner_id AND j.stem = r.stem
                   AND j.taken = r.taken AND j.fraction = r.fraction
                   AND j.make = r.make AND j.model = r.model
    WHERE r.mime <> 'image/jpeg' AND j.mime = 'image/jpeg' AND j.status = 'ready' AND r.stem <> ''
      AND NOT EXISTS (SELECT 1 FROM photo_links l WHERE l.hidden_id = r.id)
      AND NOT EXISTS (SELECT 1 FROM photo_links l WHERE l.shown_id = j.id AND l.kind = 'raw')
)
SELECT raw_id, jpeg_id FROM pairs
WHERE jpeg_matches = 1 AND raw_matches = 1
  AND (sqlc.narg(ids)::bigint[] IS NULL
       OR raw_id = ANY (sqlc.narg(ids)::bigint[]) OR jpeg_id = ANY (sqlc.narg(ids)::bigint[]))
ORDER BY raw_id;

-- Makes has_raw of an owner's photos say whether a RAW under them still has its file. One whose
-- file a library folder no longer has stays linked, so that it is back when the file is.
-- name: SyncHasRAW :exec
WITH RECURSIVE up AS (
    SELECT l.shown_id AS id,
           NOT EXISTS (SELECT 1 FROM photo_files f
                       WHERE f.photo_id = r.id AND f.state = 'source' AND f.missing_since IS NOT NULL) AS there
    FROM photo_links l
    JOIN photos r ON r.id = l.hidden_id
    WHERE l.kind = 'raw' AND r.owner_id = @owner_id
    UNION
    SELECT l.shown_id, up.there FROM up JOIN photo_links l ON l.hidden_id = up.id
),
tops AS (
    SELECT up.id, bool_or(up.there) AS has_raw
    FROM up
    WHERE NOT EXISTS (SELECT 1 FROM photo_links l WHERE l.hidden_id = up.id)
    GROUP BY up.id
)
UPDATE photos p
SET has_raw = tops.has_raw, updated_at = now()
FROM tops
WHERE p.id = tops.id AND p.has_raw <> tops.has_raw;

-- Makes the RAW under a photo a photo of its own, when the file of the one above is gone and the
-- RAW's is there. It is shown in its place, so it gets the albums, the covers, the shares,
-- the visibility, the tags, the marks and the description as they are there, and nothing it had
-- itself before. The photo above keeps its own for when its file is back. Run under LockPhotoLinks.
-- name: DetachRAW :execrows
WITH pair AS (
    SELECT l.hidden_id AS raw_id, l.shown_id AS top_id
    FROM photo_links l
    JOIN photos r ON r.id = l.hidden_id
    WHERE l.shown_id = @photo_id AND l.kind = 'raw'
      AND r.deleted_at IS NULL AND r.purged_at IS NULL
      AND NOT EXISTS (SELECT 1 FROM photo_links a WHERE a.hidden_id = l.shown_id)
      AND NOT EXISTS (SELECT 1 FROM photo_files f
                      WHERE f.photo_id = r.id AND f.state = 'source' AND f.missed_scans > 0)
),
unlinked AS (
    DELETE FROM photo_links l USING pair WHERE l.hidden_id = pair.raw_id
),
albums_removed AS (
    DELETE FROM album_photos o USING pair
    WHERE o.photo_id = pair.raw_id
      AND NOT EXISTS (SELECT 1 FROM album_photos t WHERE t.photo_id = pair.top_id AND t.album_id = o.album_id)
),
albums_added AS (
    INSERT INTO album_photos (album_id, photo_id, added_at)
    SELECT t.album_id, pair.raw_id, t.added_at FROM album_photos t JOIN pair ON t.photo_id = pair.top_id
    ON CONFLICT DO NOTHING
),
covers_moved AS (
    UPDATE albums a SET cover_photo_id = pair.raw_id FROM pair WHERE a.cover_photo_id = pair.top_id
),
shares_removed AS (
    DELETE FROM photo_shares o USING pair
    WHERE o.photo_id = pair.raw_id
      AND NOT EXISTS (SELECT 1 FROM photo_shares t WHERE t.photo_id = pair.top_id AND t.user_id = o.user_id)
),
shares_added AS (
    INSERT INTO photo_shares (photo_id, user_id)
    SELECT pair.raw_id, t.user_id FROM photo_shares t JOIN pair ON t.photo_id = pair.top_id
    ON CONFLICT DO NOTHING
),
favorites_removed AS (
    DELETE FROM photo_favorites o USING pair
    WHERE o.photo_id = pair.raw_id
      AND NOT EXISTS (SELECT 1 FROM photo_favorites t WHERE t.photo_id = pair.top_id AND t.user_id = o.user_id)
),
favorites_added AS (
    INSERT INTO photo_favorites (user_id, photo_id)
    SELECT t.user_id, pair.raw_id FROM photo_favorites t JOIN pair ON t.photo_id = pair.top_id
    ON CONFLICT DO NOTHING
),
archive_removed AS (
    DELETE FROM photo_archive o USING pair
    WHERE o.photo_id = pair.raw_id
      AND NOT EXISTS (SELECT 1 FROM photo_archive t WHERE t.photo_id = pair.top_id AND t.user_id = o.user_id)
),
archive_added AS (
    INSERT INTO photo_archive (user_id, photo_id)
    SELECT t.user_id, pair.raw_id FROM photo_archive t JOIN pair ON t.photo_id = pair.top_id
    ON CONFLICT DO NOTHING
),
tags_removed AS (
    DELETE FROM photo_tags o USING pair
    WHERE o.photo_id = pair.raw_id
      AND NOT EXISTS (SELECT 1 FROM photo_tags t WHERE t.photo_id = pair.top_id AND t.tag_id = o.tag_id)
),
tags_added AS (
    INSERT INTO photo_tags (tag_id, photo_id)
    SELECT t.tag_id, pair.raw_id FROM photo_tags t JOIN pair ON t.photo_id = pair.top_id
    ON CONFLICT DO NOTHING
),
top_marked AS (
    UPDATE photos p SET has_raw = false, updated_at = now() FROM pair WHERE p.id = pair.top_id
)
UPDATE photos r
SET visibility = p.visibility, description = p.description, updated_at = now()
FROM pair JOIN photos p ON p.id = pair.top_id
WHERE r.id = pair.raw_id;

-- Hides an original under its edited copy or a RAW under its JPEG.
-- The photo shown at the top takes over what the original
-- had, so that nobody loses the photo: its albums, the album covers it was,
-- its direct shares, visibility to all users, its tags, every user's
-- favorite marks and archive, its motion, its RAW (has_raw), and its description if the copy
-- has none. The video of a Live Photo paired with the copy moves to the
-- original, which it belongs to, when the original has none. Both move updated_at, so that open
-- pages drop the original. Run under LockPhotoLinks.
-- name: LinkPhotoVersion :execrows
WITH link AS (
    INSERT INTO photo_links (hidden_id, shown_id, kind)
    SELECT o.id, e.id, @kind::text
    FROM photos e
    JOIN photos o ON o.id = @hidden_id AND o.owner_id = e.owner_id
    WHERE e.id = @shown_id
      AND e.status = 'ready' AND (o.status = 'ready' OR (o.status = 'failed' AND @kind::text = 'raw'))
      AND e.deleted_at IS NULL AND o.deleted_at IS NULL
      AND NOT EXISTS (
          SELECT 1 FROM photo_links l
          WHERE l.hidden_id = o.id OR (l.hidden_id = e.id AND @kind::text = 'edited')
      )
    ON CONFLICT DO NOTHING
    RETURNING hidden_id, shown_id
),
transfer AS (
    SELECT hidden_id, CASE WHEN @kind::text = 'raw' THEN photo_top(shown_id) ELSE shown_id END AS shown_id
    FROM link
),
albums_added AS (
    INSERT INTO album_photos (album_id, photo_id)
    SELECT ap.album_id, transfer.shown_id FROM album_photos ap JOIN transfer ON ap.photo_id = transfer.hidden_id
    ON CONFLICT DO NOTHING
),
covers_moved AS (
    UPDATE albums a SET cover_photo_id = transfer.shown_id FROM transfer WHERE a.cover_photo_id = transfer.hidden_id
),
shares_added AS (
    INSERT INTO photo_shares (photo_id, user_id)
    SELECT transfer.shown_id, s.user_id FROM photo_shares s JOIN transfer ON s.photo_id = transfer.hidden_id
    ON CONFLICT DO NOTHING
),
favorites_moved AS (
    INSERT INTO photo_favorites (user_id, photo_id)
    SELECT f.user_id, transfer.shown_id FROM photo_favorites f JOIN transfer ON f.photo_id = transfer.hidden_id
    ON CONFLICT DO NOTHING
),
archive_moved AS (
    INSERT INTO photo_archive (user_id, photo_id)
    SELECT a.user_id, transfer.shown_id FROM photo_archive a JOIN transfer ON a.photo_id = transfer.hidden_id
    ON CONFLICT DO NOTHING
),
tags_added AS (
    INSERT INTO photo_tags (tag_id, photo_id)
    SELECT t.tag_id, transfer.shown_id FROM photo_tags t JOIN transfer ON t.photo_id = transfer.hidden_id
    ON CONFLICT DO NOTHING
),
video_moved AS (
    UPDATE photo_links v SET shown_id = link.hidden_id
    FROM link
    WHERE v.shown_id = link.shown_id AND v.kind = 'live' AND @kind::text = 'edited'
      AND NOT EXISTS (SELECT 1 FROM photo_links w WHERE w.shown_id = link.hidden_id AND w.kind = 'live')
    RETURNING v.hidden_id
),
original_marked AS (
    UPDATE photos o
    SET has_motion = o.has_motion OR EXISTS (SELECT 1 FROM video_moved), updated_at = now()
    FROM link
    WHERE o.id = link.hidden_id
)
UPDATE photos e
SET visibility = CASE WHEN o.visibility = 'all' THEN 'all' ELSE e.visibility END,
    has_motion = e.has_motion OR o.has_motion,
    has_raw = e.has_raw OR o.has_raw OR is_raw_mime(o.mime),
    description = CASE WHEN e.description = '' THEN o.description ELSE e.description END,
    updated_at = now()
FROM transfer
JOIN photos o ON o.id = transfer.hidden_id
WHERE e.id = transfer.shown_id;
