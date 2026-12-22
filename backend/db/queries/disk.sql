-- name: GetStorageSettings :one
SELECT * FROM storage_settings WHERE id = 1;

-- name: UpdateStorageSettings :one
UPDATE storage_settings SET reserve_bytes = $1 WHERE id = 1
RETURNING *;

-- name: ListVolumeReports :many
SELECT * FROM volume_reports ORDER BY component;
