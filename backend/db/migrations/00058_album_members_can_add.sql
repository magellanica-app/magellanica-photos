-- +goose Up

-- Whether everyone who sees the album can add their own photos to it.
ALTER TABLE albums ADD COLUMN members_can_add boolean NOT NULL DEFAULT false;

-- The one place that says who can add to an album. An administrator's view of
-- all albums gives no right.
-- +goose StatementBegin
CREATE FUNCTION album_can_add(album albums, user_id bigint)
RETURNS boolean
LANGUAGE sql STABLE
AS $$
    SELECT album.owner_id = user_id
        OR (album.members_can_add AND album_visible_to(album, user_id, false))
        OR EXISTS (SELECT 1 FROM album_shares s WHERE s.album_id = album.id AND s.user_id = album_can_add.user_id AND s.can_add)
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION album_can_add(albums, bigint);
ALTER TABLE albums DROP COLUMN members_can_add;
