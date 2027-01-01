-- +goose Up

-- A random id made once for this database. It stays the same after a restore from a dump, and a
-- server set up apart has its own.
CREATE TABLE server_identity (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    id        uuid NOT NULL DEFAULT gen_random_uuid()
);
INSERT INTO server_identity DEFAULT VALUES;

-- +goose Down
DROP TABLE server_identity;
