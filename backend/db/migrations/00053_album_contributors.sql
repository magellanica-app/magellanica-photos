-- +goose Up

-- Whether the user a share names can add their own photos to the album.
ALTER TABLE album_shares ADD COLUMN can_add boolean NOT NULL DEFAULT false;

-- A photo of another user than the album's owner is in the album only while
-- that user can see the album. The row stays when the access goes, so the photo
-- returns with it. Every reader of album_photos repeats this condition:
--   a.owner_id = p.owner_id OR album_visible_to(a, p.owner_id, false)
-- The first part spares a function call for each of the owner's own photos.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION photo_in_visible_album(photo photos, viewer_id bigint)
RETURNS boolean
LANGUAGE sql STABLE
AS $$
    SELECT EXISTS (
        SELECT 1
        FROM album_photos ap
        JOIN albums a ON a.id = ap.album_id
        WHERE ap.photo_id = photo.id AND album_visible_to(a, viewer_id, false)
          AND (a.owner_id = photo.owner_id OR album_visible_to(a, photo.owner_id, false))
    )
$$;
-- +goose StatementEnd

-- +goose Down
-- The earlier code shows every photo of an album without asking whether its
-- owner still has access, so other users' photos leave the albums.
DELETE FROM album_photos ap USING albums a, photos p
WHERE ap.album_id = a.id AND ap.photo_id = p.id AND p.owner_id <> a.owner_id;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION photo_in_visible_album(photo photos, viewer_id bigint)
RETURNS boolean
LANGUAGE sql STABLE
AS $$
    SELECT EXISTS (
        SELECT 1
        FROM album_photos ap
        JOIN albums a ON a.id = ap.album_id
        WHERE ap.photo_id = photo.id AND album_visible_to(a, viewer_id, false)
    )
$$;
-- +goose StatementEnd

DELETE FROM webdav_albums l USING albums a WHERE l.album_id = a.id AND l.user_id <> a.owner_id;
ALTER TABLE album_shares DROP COLUMN can_add;
