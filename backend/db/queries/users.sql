-- name: CreateUser :one
INSERT INTO users (login, password_hash, role) VALUES (@login, @password_hash, @role) RETURNING *;

-- name: GetUser :one
SELECT * FROM users WHERE id = @id;

-- name: GetUserByLogin :one
SELECT * FROM users WHERE lower(login) = lower(@login);

-- name: ListUsers :many
SELECT * FROM users ORDER BY lower(login);

-- name: SetUserRole :exec
UPDATE users SET role = @role WHERE id = @id;

-- name: SetUserDisabled :exec
UPDATE users SET disabled = @disabled WHERE id = @id;

-- name: SetUserPassword :exec
UPDATE users SET password_hash = @password_hash WHERE id = @id;

-- name: SetUserSharedIncludesAlbums :one
UPDATE users SET shared_includes_albums = @shared_includes_albums WHERE id = @id RETURNING *;

-- The logins of all users, to choose from when sharing and to name the authors
-- of photos. Disabled users are marked, as nothing new is shared with them.
-- name: ListUserLogins :many
SELECT id, login, disabled FROM users ORDER BY lower(login);

-- name: SetUserViewerShowsOriginals :one
UPDATE users SET viewer_shows_originals = @viewer_shows_originals WHERE id = @id RETURNING *;

-- name: SetUserViewerHiddenFields :one
UPDATE users SET viewer_hidden_fields = @viewer_hidden_fields WHERE id = @id RETURNING *;

-- name: SetUserNavigationHiddenOnPhones :one
UPDATE users SET navigation_hidden_on_phones = @navigation_hidden_on_phones WHERE id = @id RETURNING *;

-- name: SetUserGridSquares :one
UPDATE users SET grid_squares = @grid_squares WHERE id = @id RETURNING *;

-- name: SetUserGridSize :one
UPDATE users SET grid_size = @grid_size WHERE id = @id RETURNING *;

-- name: SetUserTimelineIncludesShared :one
UPDATE users SET timeline_includes_shared = @timeline_includes_shared WHERE id = @id RETURNING *;

-- name: SetUserAlbumsIncludeShared :one
UPDATE users SET albums_include_shared = @albums_include_shared WHERE id = @id RETURNING *;

-- name: SetUserLanguage :one
UPDATE users SET language = @language WHERE id = @id RETURNING *;
