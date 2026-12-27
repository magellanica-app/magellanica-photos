-- name: CreateSession :exec
INSERT INTO sessions (token_hash, user_id, expires_at, activity_id, client)
VALUES (@token_hash, @user_id, @expires_at, sqlc.narg(activity_id), @client);

-- name: GetSessionUser :one
SELECT sqlc.embed(u), s.activity_id, s.last_used_at
FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE s.token_hash = @token_hash AND s.expires_at > now() AND NOT u.disabled;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash = @token_hash;

-- name: DeleteUserSessions :exec
DELETE FROM sessions WHERE user_id = @user_id;

-- name: DeleteUserSessionsExcept :exec
DELETE FROM sessions WHERE user_id = @user_id AND token_hash <> @token_hash;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions WHERE expires_at <= now();

-- Written at most once in a while, not on every request.
-- name: TouchSession :exec
UPDATE sessions SET last_used_at = now() WHERE token_hash = @token_hash;

-- name: ListUserSessions :many
SELECT id, client, created_at, last_used_at, (token_hash = @token_hash)::boolean AS current
FROM sessions
WHERE user_id = @user_id AND expires_at > now()
ORDER BY last_used_at DESC, id DESC;

-- name: DeleteUserSession :execrows
DELETE FROM sessions WHERE id = @id AND user_id = @user_id;
