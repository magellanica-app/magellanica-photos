-- +goose Up

-- Everything an administrator changes in the interface, in one row. It replaces a table per section.
CREATE TABLE system_settings (
    id                           smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    preview_format               text NOT NULL DEFAULT 'webp' CHECK (preview_format IN ('webp', 'jpeg')),
    preview_webp_quality         integer NOT NULL DEFAULT 75 CHECK (preview_webp_quality BETWEEN 1 AND 100),
    preview_webp_effort          integer NOT NULL DEFAULT 2 CHECK (preview_webp_effort BETWEEN 0 AND 6),
    preview_jpeg_quality         integer NOT NULL DEFAULT 80 CHECK (preview_jpeg_quality BETWEEN 1 AND 100),
    preview_grid_edge            integer NOT NULL DEFAULT 400 CHECK (preview_grid_edge BETWEEN 200 AND 800),
    preview_viewer_edge          integer NOT NULL DEFAULT 2048 CHECK (preview_viewer_edge BETWEEN 1024 AND 4096),
    metadata_show_location       boolean NOT NULL DEFAULT false,
    video_transcode              text NOT NULL DEFAULT 'view' CHECK (video_transcode IN ('off', 'upload', 'view')),
    media_warm                   boolean NOT NULL DEFAULT false,
    sign_in_create_users         boolean NOT NULL DEFAULT false,
    sign_in_allowed              text[] NOT NULL DEFAULT '{}',
    sign_in_password_admins_only boolean NOT NULL DEFAULT false,
    storage_reserve_bytes        bigint NOT NULL DEFAULT 1073741824 CHECK (storage_reserve_bytes >= 0),
    face_retry_min_score         real NOT NULL DEFAULT 0.75 CHECK (face_retry_min_score > 0 AND face_retry_min_score < 1),
    -- Set by a migration when every owner's faces need grouping again; the
    -- application queues the regroupings at its next start and clears it.
    face_regroup_pending         boolean NOT NULL DEFAULT false
);
INSERT INTO system_settings DEFAULT VALUES;

UPDATE system_settings SET preview_format = o.format, preview_webp_quality = o.webp_quality,
    preview_webp_effort = o.webp_effort, preview_jpeg_quality = o.jpeg_quality,
    preview_grid_edge = o.grid_edge, preview_viewer_edge = o.viewer_edge
FROM preview_settings o;
UPDATE system_settings SET metadata_show_location = o.show_location FROM metadata_settings o;
UPDATE system_settings SET video_transcode = o.transcode FROM video_settings o;
UPDATE system_settings SET media_warm = o.warm FROM media_settings o;
UPDATE system_settings SET sign_in_create_users = o.create_users, sign_in_allowed = o.allowed,
    sign_in_password_admins_only = o.password_admins_only
FROM sign_in_settings o;
UPDATE system_settings SET storage_reserve_bytes = o.reserve_bytes FROM storage_settings o;
UPDATE system_settings SET face_retry_min_score = o.retry_min_score, face_regroup_pending = o.regroup_pending
FROM face_settings o;

DROP TABLE preview_settings, metadata_settings, video_settings, media_settings, sign_in_settings,
    storage_settings, face_settings;

-- The backup service of compose files from 0.8.0 to 0.9.0 reads the reserve under this name, and
-- would quietly do without it if the image were updated and the compose file not.
CREATE VIEW storage_settings AS SELECT storage_reserve_bytes AS reserve_bytes FROM system_settings;

-- +goose Down
DROP VIEW storage_settings;

CREATE TABLE preview_settings (
    id           smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    format       text NOT NULL DEFAULT 'webp' CHECK (format IN ('webp', 'jpeg')),
    webp_quality integer NOT NULL DEFAULT 75 CHECK (webp_quality BETWEEN 1 AND 100),
    webp_effort  integer NOT NULL DEFAULT 2 CHECK (webp_effort BETWEEN 0 AND 6),
    jpeg_quality integer NOT NULL DEFAULT 80 CHECK (jpeg_quality BETWEEN 1 AND 100),
    grid_edge    integer NOT NULL DEFAULT 400 CHECK (grid_edge BETWEEN 200 AND 800),
    viewer_edge  integer NOT NULL DEFAULT 2048 CHECK (viewer_edge BETWEEN 1024 AND 4096)
);
INSERT INTO preview_settings (format, webp_quality, webp_effort, jpeg_quality, grid_edge, viewer_edge)
SELECT preview_format, preview_webp_quality, preview_webp_effort, preview_jpeg_quality, preview_grid_edge, preview_viewer_edge
FROM system_settings;

CREATE TABLE metadata_settings (
    id            smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    show_location boolean NOT NULL DEFAULT false
);
INSERT INTO metadata_settings (show_location) SELECT metadata_show_location FROM system_settings;

CREATE TABLE video_settings (
    id        smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    transcode text NOT NULL DEFAULT 'view' CHECK (transcode IN ('off', 'upload', 'view'))
);
INSERT INTO video_settings (transcode) SELECT video_transcode FROM system_settings;

CREATE TABLE media_settings (
    id   smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    warm boolean NOT NULL DEFAULT false
);
INSERT INTO media_settings (warm) SELECT media_warm FROM system_settings;

CREATE TABLE sign_in_settings (
    id                   smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    create_users         boolean NOT NULL DEFAULT false,
    allowed              text[] NOT NULL DEFAULT '{}',
    password_admins_only boolean NOT NULL DEFAULT false
);
INSERT INTO sign_in_settings (create_users, allowed, password_admins_only)
SELECT sign_in_create_users, sign_in_allowed, sign_in_password_admins_only FROM system_settings;

CREATE TABLE storage_settings (
    id            smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    reserve_bytes bigint NOT NULL DEFAULT 1073741824 CHECK (reserve_bytes >= 0)
);
INSERT INTO storage_settings (reserve_bytes) SELECT storage_reserve_bytes FROM system_settings;

CREATE TABLE face_settings (
    id              smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    retry_min_score real NOT NULL DEFAULT 0.75 CHECK (retry_min_score > 0 AND retry_min_score < 1),
    regroup_pending boolean NOT NULL DEFAULT false
);
INSERT INTO face_settings (retry_min_score, regroup_pending)
SELECT face_retry_min_score, face_regroup_pending FROM system_settings;

DROP TABLE system_settings;
