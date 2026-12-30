-- These three queries return the same columns, so the handlers can treat their rows alike.
-- name: ListAlbums :many
SELECT a.id, a.owner_id, a.name, a.created_at, a.cover_photo_id AS chosen_cover_id,
       (a.visibility = 'all' OR EXISTS (SELECT 1 FROM album_shares s WHERE s.album_id = a.id))::boolean AS shared,
       (SELECT count(*)
        FROM album_photos ap JOIN photos p ON p.id = ap.photo_id
        WHERE ap.album_id = a.id AND p.deleted_at IS NULL AND p.status <> 'pending'
          AND (p.owner_id = a.owner_id OR album_visible_to(a, p.owner_id, false))
  AND (NOT @own_only::boolean OR p.owner_id = a.owner_id)
          AND NOT EXISTS (SELECT 1 FROM photo_links l WHERE l.hidden_id = p.id))::bigint AS photo_count,
       COALESCE(cover.id, 0)::bigint AS cover_id,
       -- Part of the address of the cover's preview, as of any preview.
       COALESCE(cover.preview_version, 0)::integer AS cover_version,
       album_can_add(a, @owner_id::bigint) AS can_add,
       (EXISTS (SELECT 1 FROM album_shares s WHERE s.album_id = a.id AND s.can_add)
        OR (a.members_can_add AND (a.visibility = 'all' OR EXISTS (SELECT 1 FROM album_shares s WHERE s.album_id = a.id)))
        OR EXISTS (SELECT 1 FROM album_photos ap JOIN photos p ON p.id = ap.photo_id
                   WHERE ap.album_id = a.id AND p.owner_id <> a.owner_id AND p.deleted_at IS NULL
                     AND album_visible_to(a, p.owner_id, false)))::boolean AS collaborative,
       -- A working public link, told to those whose photos it shows or may show.
       (EXISTS (SELECT 1 FROM album_links l JOIN users u ON u.id = a.owner_id
                WHERE l.album_id = a.id AND (l.expires_at IS NULL OR l.expires_at > now()) AND NOT u.disabled)
        AND (album_can_add(a, @owner_id::bigint)
             OR (EXISTS (SELECT 1 FROM album_photos ap JOIN photos p ON p.id = ap.photo_id
                         WHERE ap.album_id = a.id AND p.owner_id = @owner_id::bigint AND p.deleted_at IS NULL)
                 AND album_visible_to(a, @owner_id::bigint, false))))::boolean AS public_link
FROM albums a
LEFT JOIN LATERAL (SELECT p.id, p.preview_version
                 FROM album_photos ap JOIN photos p ON p.id = ap.photo_id
                 WHERE ap.album_id = a.id AND p.deleted_at IS NULL
                   AND (p.owner_id = a.owner_id OR album_visible_to(a, p.owner_id, false))
  AND (NOT @own_only::boolean OR p.owner_id = a.owner_id)
                   AND NOT EXISTS (SELECT 1 FROM photo_links l WHERE l.hidden_id = p.id) AND p.status = 'ready'
                 ORDER BY p.id = a.cover_photo_id DESC NULLS LAST, p.sort_at DESC, p.id DESC
                 LIMIT 1) cover ON true
WHERE a.owner_id = @owner_id::bigint
  AND (sqlc.narg(id)::bigint IS NULL OR a.id = sqlc.narg(id)::bigint)
ORDER BY lower(a.name), a.id;

-- name: ListSharedAlbums :many
SELECT a.id, a.owner_id, a.name, a.created_at, a.cover_photo_id AS chosen_cover_id,
       (a.visibility = 'all' OR EXISTS (SELECT 1 FROM album_shares s WHERE s.album_id = a.id))::boolean AS shared,
       (SELECT count(*)
        FROM album_photos ap JOIN photos p ON p.id = ap.photo_id
        WHERE ap.album_id = a.id AND p.deleted_at IS NULL AND p.status <> 'pending'
          AND (p.owner_id = a.owner_id OR album_visible_to(a, p.owner_id, false))
          AND NOT EXISTS (SELECT 1 FROM photo_links l WHERE l.hidden_id = p.id))::bigint AS photo_count,
       COALESCE(cover.id, 0)::bigint AS cover_id,
       -- Part of the address of the cover's preview, as of any preview.
       COALESCE(cover.preview_version, 0)::integer AS cover_version,
       album_can_add(a, @viewer_id::bigint) AS can_add,
       (EXISTS (SELECT 1 FROM album_shares s WHERE s.album_id = a.id AND s.can_add)
        OR (a.members_can_add AND (a.visibility = 'all' OR EXISTS (SELECT 1 FROM album_shares s WHERE s.album_id = a.id)))
        OR EXISTS (SELECT 1 FROM album_photos ap JOIN photos p ON p.id = ap.photo_id
                   WHERE ap.album_id = a.id AND p.owner_id <> a.owner_id AND p.deleted_at IS NULL
                     AND album_visible_to(a, p.owner_id, false)))::boolean AS collaborative,
       -- A working public link, told to those whose photos it shows or may show.
       (EXISTS (SELECT 1 FROM album_links l JOIN users u ON u.id = a.owner_id
                WHERE l.album_id = a.id AND (l.expires_at IS NULL OR l.expires_at > now()) AND NOT u.disabled)
        AND (album_can_add(a, @viewer_id::bigint)
             OR (EXISTS (SELECT 1 FROM album_photos ap JOIN photos p ON p.id = ap.photo_id
                         WHERE ap.album_id = a.id AND p.owner_id = @viewer_id::bigint AND p.deleted_at IS NULL)
                 AND album_visible_to(a, @viewer_id::bigint, false))))::boolean AS public_link
FROM albums a
LEFT JOIN LATERAL (SELECT p.id, p.preview_version
                 FROM album_photos ap JOIN photos p ON p.id = ap.photo_id
                 WHERE ap.album_id = a.id AND p.deleted_at IS NULL
                   AND (p.owner_id = a.owner_id OR album_visible_to(a, p.owner_id, false))
                   AND NOT EXISTS (SELECT 1 FROM photo_links l WHERE l.hidden_id = p.id) AND p.status = 'ready'
                 ORDER BY p.id = a.cover_photo_id DESC NULLS LAST, p.sort_at DESC, p.id DESC
                 LIMIT 1) cover ON true
WHERE a.owner_id <> @viewer_id::bigint
  AND album_visible_to(a, @viewer_id::bigint, false)
ORDER BY lower(a.name), a.id;

-- name: GetVisibleAlbum :one
SELECT a.id, a.owner_id, a.name, a.created_at, a.cover_photo_id AS chosen_cover_id,
       (a.visibility = 'all' OR EXISTS (SELECT 1 FROM album_shares s WHERE s.album_id = a.id))::boolean AS shared,
       (SELECT count(*)
        FROM album_photos ap JOIN photos p ON p.id = ap.photo_id
        WHERE ap.album_id = a.id AND p.deleted_at IS NULL AND p.status <> 'pending'
          AND (p.owner_id = a.owner_id OR album_visible_to(a, p.owner_id, false))
          AND NOT EXISTS (SELECT 1 FROM photo_links l WHERE l.hidden_id = p.id))::bigint AS photo_count,
       COALESCE(cover.id, 0)::bigint AS cover_id,
       -- Part of the address of the cover's preview, as of any preview.
       COALESCE(cover.preview_version, 0)::integer AS cover_version,
       album_can_add(a, @viewer_id::bigint) AS can_add,
       (EXISTS (SELECT 1 FROM album_shares s WHERE s.album_id = a.id AND s.can_add)
        OR (a.members_can_add AND (a.visibility = 'all' OR EXISTS (SELECT 1 FROM album_shares s WHERE s.album_id = a.id)))
        OR EXISTS (SELECT 1 FROM album_photos ap JOIN photos p ON p.id = ap.photo_id
                   WHERE ap.album_id = a.id AND p.owner_id <> a.owner_id AND p.deleted_at IS NULL
                     AND album_visible_to(a, p.owner_id, false)))::boolean AS collaborative,
       -- A working public link, told to those whose photos it shows or may show.
       (EXISTS (SELECT 1 FROM album_links l JOIN users u ON u.id = a.owner_id
                WHERE l.album_id = a.id AND (l.expires_at IS NULL OR l.expires_at > now()) AND NOT u.disabled)
        AND (album_can_add(a, @viewer_id::bigint)
             OR (EXISTS (SELECT 1 FROM album_photos ap JOIN photos p ON p.id = ap.photo_id
                         WHERE ap.album_id = a.id AND p.owner_id = @viewer_id::bigint AND p.deleted_at IS NULL)
                 AND album_visible_to(a, @viewer_id::bigint, false))))::boolean AS public_link
FROM albums a
LEFT JOIN LATERAL (SELECT p.id, p.preview_version
                 FROM album_photos ap JOIN photos p ON p.id = ap.photo_id
                 WHERE ap.album_id = a.id AND p.deleted_at IS NULL
                   AND (p.owner_id = a.owner_id OR album_visible_to(a, p.owner_id, false))
                   AND NOT EXISTS (SELECT 1 FROM photo_links l WHERE l.hidden_id = p.id) AND p.status = 'ready'
                 ORDER BY p.id = a.cover_photo_id DESC NULLS LAST, p.sort_at DESC, p.id DESC
                 LIMIT 1) cover ON true
WHERE a.id = @id
  AND album_visible_to(a, @viewer_id::bigint, @viewer_is_admin::boolean);

-- The albums the user sees that hold one of their own photos.
-- name: ListPhotoAlbums :many
SELECT a.id, a.name
FROM album_photos ap
JOIN albums a ON a.id = ap.album_id
JOIN photos p ON p.id = ap.photo_id
WHERE ap.photo_id = @photo_id
  AND p.owner_id = @user_id::bigint
  AND (a.owner_id = @user_id::bigint OR album_visible_to(a, @user_id::bigint, false))
ORDER BY lower(a.name), a.id;

-- name: CreateAlbum :one
INSERT INTO albums (owner_id, name) VALUES (@owner_id, @name) RETURNING id;

-- name: RenameAlbum :execrows
UPDATE albums SET name = @name WHERE id = @id AND owner_id = @owner_id;

-- name: DeleteAlbum :execrows
DELETE FROM albums WHERE id = @id AND owner_id = @owner_id;

-- A cover must be a photo of the album that is not in the trash.
-- name: SetAlbumCover :execrows
UPDATE albums a
SET cover_photo_id = @photo_id
WHERE a.id = @id
  AND a.owner_id = @owner_id
  AND EXISTS (SELECT 1
              FROM album_photos ap JOIN photos p ON p.id = ap.photo_id
              WHERE ap.album_id = a.id AND ap.photo_id = @photo_id
                AND (p.owner_id = a.owner_id OR album_visible_to(a, p.owner_id, false))
                AND p.deleted_at IS NULL AND NOT EXISTS (SELECT 1 FROM photo_links l WHERE l.hidden_id = p.id));

-- name: ClearAlbumCover :execrows
UPDATE albums SET cover_photo_id = NULL WHERE id = @id AND owner_id = @owner_id;

-- The user's own photos, into an album they own or were given the right to add to.
-- name: AddPhotosToAlbum :exec
INSERT INTO album_photos (album_id, photo_id)
SELECT a.id, p.id
FROM albums a
JOIN photos p ON p.owner_id = @user_id::bigint
WHERE a.id = @album_id
  AND album_can_add(a, @user_id::bigint)
  AND p.id = ANY (@ids::bigint[])
  AND p.deleted_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM photo_links l WHERE l.hidden_id = p.id)
ON CONFLICT DO NOTHING;

-- The album's owner takes out any photo, others only their own, also after
-- losing the right to add.
-- name: RemovePhotosFromAlbum :execrows
DELETE FROM album_photos ap
USING albums a, photos p
WHERE ap.album_id = a.id
  AND p.id = ap.photo_id
  AND a.id = @album_id
  AND (a.owner_id = @user_id::bigint
       OR (p.owner_id = @user_id::bigint AND album_visible_to(a, @user_id::bigint, false)))
  AND ap.photo_id = ANY (@ids::bigint[]);
