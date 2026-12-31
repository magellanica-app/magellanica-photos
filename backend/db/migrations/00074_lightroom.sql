-- +goose Up

-- The Lightroom plugin signs in with an app password of its own kind: it reads the edits of
-- folder_edits and nothing else. Every query filters on kind.
ALTER TABLE app_passwords DROP CONSTRAINT app_passwords_kind_check;
ALTER TABLE app_passwords ADD CONSTRAINT app_passwords_kind_check CHECK (kind IN ('webdav', 'device', 'lightroom'));

-- How far each catalog has come, as its plugin says, only to be shown: the id that counts is kept
-- in the catalog, so that one restored from a backup gets the later edits again.
CREATE TABLE lightroom_catalogs (
    token_id  bigint NOT NULL REFERENCES app_passwords (id) ON DELETE CASCADE,
    catalog   uuid NOT NULL,
    name      text NOT NULL,
    last_edit bigint NOT NULL CHECK (last_edit >= 0),
    seen_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (token_id, catalog)
);

-- +goose Down
DROP TABLE lightroom_catalogs;
DELETE FROM app_passwords WHERE kind = 'lightroom';
ALTER TABLE app_passwords DROP CONSTRAINT app_passwords_kind_check;
ALTER TABLE app_passwords ADD CONSTRAINT app_passwords_kind_check CHECK (kind IN ('webdav', 'device'));
