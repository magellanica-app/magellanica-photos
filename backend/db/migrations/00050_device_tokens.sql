-- +goose Up

-- A paired phone is an app password of another kind: the same table, token hash
-- and revocation, but a Bearer credential for the API, never a WebDAV password.
-- Every query that serves WebDAV or lists WebDAV passwords filters on kind.
ALTER TABLE app_passwords
    ADD COLUMN kind text NOT NULL DEFAULT 'webdav' CHECK (kind IN ('webdav', 'device')),
    ADD COLUMN platform text NOT NULL DEFAULT '';

-- The code a signed-in user shows as a QR for a phone to pair with. One per
-- user: a new one replaces the old. Only the hash of the code is kept.
CREATE TABLE device_pairings (
    user_id    bigint PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    code_hash  bytea NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL
);

-- +goose Down

DROP TABLE device_pairings;
DELETE FROM app_passwords WHERE kind = 'device';
ALTER TABLE app_passwords DROP COLUMN platform, DROP COLUMN kind;
