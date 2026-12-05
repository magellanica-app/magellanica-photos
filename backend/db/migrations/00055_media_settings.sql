-- +goose Up

-- How the media service reads files. warm keeps processes in each of its replicas.
CREATE TABLE media_settings (
    id   smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    warm boolean NOT NULL DEFAULT false
);
INSERT INTO media_settings DEFAULT VALUES;

-- +goose Down

DROP TABLE media_settings;
