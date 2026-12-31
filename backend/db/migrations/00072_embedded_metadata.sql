-- +goose Up

-- The keywords and the description that a photo's own file held when it was last read, so that
-- the next reading changes only what changed in it. What its XMP file said is in photo_sidecars.
-- A photo without a row had none. The description is as clean_description leaves it.
CREATE TABLE photo_embedded (
    photo_id    bigint PRIMARY KEY REFERENCES photos (id) ON DELETE CASCADE,
    tags        text[] NOT NULL,
    description text NOT NULL
);

-- The file changed and the previews are still those of the old one. Processing compares the two
-- pictures and decides whether the turn and the faces stay, in place of the triggers, which
-- dropped both for a new keyword too.
ALTER TABLE photos ADD COLUMN file_replaced boolean NOT NULL DEFAULT false;

DROP TRIGGER reset_photo_rotation ON photos;
DROP FUNCTION reset_photo_rotation();

DROP TRIGGER clear_photo_faces ON photos;
CREATE TRIGGER clear_photo_faces AFTER UPDATE OF purged_at ON photos
FOR EACH ROW WHEN (NEW.purged_at IS DISTINCT FROM OLD.purged_at)
EXECUTE FUNCTION clear_photo_faces();

-- +goose Down

DROP TRIGGER clear_photo_faces ON photos;
CREATE TRIGGER clear_photo_faces AFTER UPDATE OF purged_at, sha256 ON photos
FOR EACH ROW WHEN (NEW.purged_at IS DISTINCT FROM OLD.purged_at OR NEW.sha256 IS DISTINCT FROM OLD.sha256)
EXECUTE FUNCTION clear_photo_faces();

-- +goose StatementBegin
CREATE FUNCTION reset_photo_rotation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.rotation := 0;
    RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER reset_photo_rotation BEFORE UPDATE OF sha256 ON photos
FOR EACH ROW WHEN (NEW.sha256 IS DISTINCT FROM OLD.sha256)
EXECUTE FUNCTION reset_photo_rotation();

ALTER TABLE photos DROP COLUMN file_replaced;
DROP TABLE photo_embedded;
