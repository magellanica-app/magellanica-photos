-- +goose Up
-- What a user needs to tell their sessions apart and end one: a number that is not the token,
-- the browser and system, and the last use. No address is kept.
ALTER TABLE sessions
    ADD COLUMN id bigint NOT NULL GENERATED ALWAYS AS IDENTITY UNIQUE,
    ADD COLUMN client text NOT NULL DEFAULT '',
    ADD COLUMN last_used_at timestamptz NOT NULL DEFAULT now();

-- +goose Down
ALTER TABLE sessions
    DROP COLUMN id,
    DROP COLUMN client,
    DROP COLUMN last_used_at;
