-- +goose Up

-- The free space kept on every volume. Below it nothing new is written there.
CREATE TABLE storage_settings (
    id            smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    reserve_bytes bigint NOT NULL DEFAULT 1073741824 CHECK (reserve_bytes >= 0)
);
INSERT INTO storage_settings DEFAULT VALUES;

-- What the backup service reports about the volumes the application does not mount.
-- skipped_at is set while a dump waits for room.
CREATE TABLE volume_reports (
    component   text PRIMARY KEY CHECK (component IN ('database', 'backup')),
    device      text NOT NULL,
    free_bytes  bigint NOT NULL,
    total_bytes bigint NOT NULL,
    reported_at timestamptz NOT NULL DEFAULT now(),
    skipped_at  timestamptz
);

-- +goose Down

DROP TABLE volume_reports;
DROP TABLE storage_settings;
