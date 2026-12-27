-- name: CreateDevice :one
INSERT INTO app_passwords (user_id, name, token_hash, kind, platform)
VALUES (@user_id, @name, @token_hash, 'device', @platform)
RETURNING *;

-- name: ListDevices :many
SELECT * FROM app_passwords WHERE user_id = @user_id AND kind = 'device' ORDER BY created_at, id;

-- name: CountDevices :one
-- Phones that are idle past the cutoff stay listed, marked as expired, but are not counted against the limit.
SELECT count(*) FROM app_passwords
WHERE user_id = @user_id AND kind = 'device' AND COALESCE(last_used_at, created_at) > @cutoff;

-- name: DeleteDevice :execrows
DELETE FROM app_passwords WHERE id = @id AND user_id = @user_id AND kind = 'device';

-- name: DeleteOwnDevice :one
-- A phone leaves: its own token, however long it has been idle.
DELETE FROM app_passwords WHERE token_hash = @token_hash AND kind = 'device' RETURNING id, user_id;

-- name: GetDeviceUser :one
-- The row is found whether or not the phone has expired: the caller tells the two apart.
SELECT sqlc.embed(u), p.id AS device_id, p.last_used_at, p.created_at AS device_created_at
FROM app_passwords p
JOIN users u ON u.id = p.user_id
WHERE p.token_hash = @token_hash AND p.kind = 'device' AND NOT u.disabled;

-- name: SavePairingCode :exec
INSERT INTO device_pairings (user_id, code_hash, expires_at)
VALUES (@user_id, @code_hash, @expires_at)
ON CONFLICT (user_id) DO UPDATE SET code_hash = EXCLUDED.code_hash, expires_at = EXCLUDED.expires_at;

-- name: TakePairingCode :one
-- A code works once: the row goes with its use. An expired code is removed too, but gives nothing.
DELETE FROM device_pairings
WHERE code_hash = @code_hash
RETURNING user_id, expires_at;

-- name: ListPhotoStatesByHash :many
-- What an upload of each file would meet, by the same key ingest looks it up with.
SELECT p.sha256, p.deleted_at, p.purged_at, p.mime, p.source_path, p.size, p.damaged_at, f.problem, f.detail
FROM photos p
LEFT JOIN photo_files f ON f.photo_id = p.id AND f.state = 'source'
WHERE p.owner_id = @owner_id AND p.sha256 = ANY(@hashes::bytea[]);

-- Every phone and WebDAV app password of a user, and a pairing code still waiting.
-- name: DisconnectUserApps :exec
WITH codes AS (DELETE FROM device_pairings d WHERE d.user_id = @user_id)
DELETE FROM app_passwords p WHERE p.user_id = @user_id;
