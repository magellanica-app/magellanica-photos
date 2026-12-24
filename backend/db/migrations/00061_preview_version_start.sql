-- +goose Up
-- The address of a preview is the photo's id and this version, and browsers keep it for a year
-- without asking again. Ids start over when a database is emptied or restored from an earlier
-- dump, as the demo's is every night, so a new photo must not start at the version an earlier
-- photo of its id had: a browser would go on showing that one.
ALTER TABLE photos ALTER COLUMN preview_version SET DEFAULT (floor(random() * 1000000000)::integer + 1);

-- +goose Down
ALTER TABLE photos ALTER COLUMN preview_version SET DEFAULT 0;
