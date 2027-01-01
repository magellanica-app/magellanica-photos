-- name: CreateLightroomToken :one
INSERT INTO app_passwords (user_id, name, token_hash, kind)
VALUES (@user_id, @name, @token_hash, 'lightroom')
RETURNING *;

-- name: ListLightroomTokens :many
SELECT * FROM app_passwords WHERE user_id = @user_id AND kind = 'lightroom' ORDER BY created_at, id;

-- name: DeleteLightroomToken :execrows
DELETE FROM app_passwords WHERE id = @id AND user_id = @user_id AND kind = 'lightroom';

-- Whether the plugin concerns a user: one with a library folder, or with a token left from one.
-- name: UsesLightroom :one
SELECT (EXISTS (SELECT 1 FROM library_folders f WHERE f.owner_id = @user_id)
        OR EXISTS (SELECT 1 FROM app_passwords p WHERE p.user_id = @user_id AND p.kind = 'lightroom'))::boolean;

-- name: GetLightroomUser :one
SELECT sqlc.embed(u), p.id AS token_id, p.last_used_at
FROM app_passwords p
JOIN users u ON u.id = p.user_id
WHERE p.token_hash = @token_hash AND p.kind = 'lightroom' AND NOT u.disabled;

-- The catalogs of a user's tokens, with the number of photos whose edits each has not taken yet.
-- name: ListLightroomCatalogs :many
SELECT c.token_id, c.name, c.seen_at,
       (SELECT count(DISTINCT e.photo_id) FROM folder_edits e
        WHERE e.owner_id = p.user_id AND e.id > c.last_edit)::bigint AS waiting
FROM lightroom_catalogs c
JOIN app_passwords p ON p.id = c.token_id
WHERE p.user_id = @user_id
ORDER BY c.token_id, c.seen_at DESC, c.catalog;

-- name: CountLightroomCatalogs :one
SELECT count(*) FROM lightroom_catalogs WHERE token_id = @token_id AND catalog <> @catalog;

-- The number may also go down, as when a catalog is restored from a backup.
-- name: SaveLightroomCatalog :exec
INSERT INTO lightroom_catalogs (token_id, catalog, name, last_edit)
VALUES (@token_id, @catalog, @name, @last_edit)
ON CONFLICT (token_id, catalog) DO UPDATE
SET name = excluded.name, last_edit = excluded.last_edit, seen_at = now();

-- The highest id an edit ever got here, zero before the first.
-- name: LastFolderEditID :one
SELECT coalesce(pg_sequence_last_value(pg_get_serial_sequence('folder_edits', 'id')::regclass), 0)::bigint;

-- name: GetServerIdentity :one
SELECT id FROM server_identity;

-- name: ListOwnLibraryFolders :many
SELECT id, path FROM library_folders WHERE owner_id = @owner_id ORDER BY path;

-- One owner's edits after an id, oldest first, with where each file is now. A photo whose file is
-- no longer read from a folder has none. A file that changed after its photo was deleted may hold
-- another picture by now, or one that is worked on again.
-- name: ListFolderEdits :many
SELECT e.id, e.photo_id, e.kind, e.value, e.previous, f.folder_id, f.path,
       coalesce(f.missing_since IS NULL AND f.mtime <= e.created_at AND f.size = p.size, false)::boolean AS deletable
FROM folder_edits e
JOIN photos p ON p.id = e.photo_id
LEFT JOIN photo_files f ON f.photo_id = e.photo_id AND f.state = 'source'
WHERE e.owner_id = @owner_id AND e.id > @after
  AND (cardinality(@photo_ids::bigint[]) = 0 OR e.photo_id = ANY (@photo_ids::bigint[]))
ORDER BY e.id
LIMIT @max_rows;
