-- name: GetSystemSettings :one
SELECT * FROM system_settings;

-- name: UpdatePreviewSettings :one
UPDATE system_settings
SET preview_format = @format,
    preview_webp_quality = @webp_quality,
    preview_webp_effort = @webp_effort,
    preview_jpeg_quality = @jpeg_quality,
    preview_grid_edge = @grid_edge,
    preview_viewer_edge = @viewer_edge
RETURNING *;

-- name: UpdateMetadataSettings :one
UPDATE system_settings SET metadata_show_location = @show_location RETURNING *;

-- name: UpdateVideoSettings :one
UPDATE system_settings SET video_transcode = @transcode RETURNING *;

-- name: UpdateMediaSettings :one
UPDATE system_settings SET media_warm = @warm RETURNING *;

-- name: UpdateSignInSettings :one
UPDATE system_settings
SET sign_in_create_users = @create_users,
    sign_in_allowed = @allowed,
    sign_in_password_admins_only = @password_admins_only
RETURNING *;

-- name: UpdateStorageSettings :one
UPDATE system_settings SET storage_reserve_bytes = @reserve_bytes RETURNING *;
