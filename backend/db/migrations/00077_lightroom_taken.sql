-- +goose Up

-- The highest edit that any catalog of a user has taken over. What came of the edits up to it is
-- back in the files, so the photo as it is now counts for them. It outlives the tokens and their
-- catalogs, as a new computer often follows an old one whose token is revoked.
CREATE TABLE lightroom_taken (
    owner_id  bigint PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    last_edit bigint NOT NULL CHECK (last_edit >= 0)
);
INSERT INTO lightroom_taken (owner_id, last_edit)
SELECT p.user_id, max(c.last_edit) FROM lightroom_catalogs c JOIN app_passwords p ON p.id = c.token_id GROUP BY p.user_id;

-- +goose Down
DROP TABLE lightroom_taken;
