-- +goose Up
-- The albums of a disabled user, and what the user shared directly or with everyone, are hidden
-- from everyone but the owner and the administrators. What the user added to other people's albums
-- stays there.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION album_visible_to(album albums, viewer_id bigint, viewer_is_admin boolean)
RETURNS boolean
LANGUAGE sql STABLE
AS $$
    SELECT viewer_is_admin
        OR album.owner_id = viewer_id
        OR ((album.visibility = 'all'
             OR EXISTS (SELECT 1 FROM album_shares s WHERE s.album_id = album.id AND s.user_id = viewer_id))
            AND NOT EXISTS (SELECT 1 FROM users u WHERE u.id = album.owner_id AND u.disabled))
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION photo_shared_directly(photo photos, viewer_id bigint)
RETURNS boolean
LANGUAGE sql STABLE
AS $$
    SELECT (photo.visibility = 'all'
            OR EXISTS (SELECT 1 FROM photo_shares s WHERE s.photo_id = photo.id AND s.user_id = viewer_id))
        AND NOT EXISTS (SELECT 1 FROM users u WHERE u.id = photo.owner_id AND u.disabled)
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION album_visible_to(album albums, viewer_id bigint, viewer_is_admin boolean)
RETURNS boolean
LANGUAGE sql STABLE
AS $$
    SELECT viewer_is_admin
        OR album.owner_id = viewer_id
        OR album.visibility = 'all'
        OR EXISTS (SELECT 1 FROM album_shares s WHERE s.album_id = album.id AND s.user_id = viewer_id)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION photo_shared_directly(photo photos, viewer_id bigint)
RETURNS boolean
LANGUAGE sql STABLE
AS $$
    SELECT photo.visibility = 'all'
        OR EXISTS (SELECT 1 FROM photo_shares s WHERE s.photo_id = photo.id AND s.user_id = viewer_id)
$$;
-- +goose StatementEnd
