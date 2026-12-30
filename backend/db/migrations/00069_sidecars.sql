-- +goose Up

-- What the XMP file next to a photo said when it was last read, so that the next reading changes
-- only what changed in it. The description is as clean_description leaves it.
CREATE TABLE photo_sidecars (
    photo_id    bigint PRIMARY KEY REFERENCES photos (id) ON DELETE CASCADE,
    path        text NOT NULL,
    size        bigint NOT NULL,
    mtime       timestamptz NOT NULL,
    tags        text[] NOT NULL,
    description text NOT NULL,
    taken_at    timestamptz,
    latitude    double precision,
    longitude   double precision,
    CONSTRAINT photo_sidecars_location CHECK ((latitude IS NULL) = (longitude IS NULL))
);

-- The photo whose sidecar put the tag there; NULL for a tag a user added. Only the former is
-- taken off when it leaves the sidecar. It may be another photo than the tagged one: the RAW
-- hidden under it.
ALTER TABLE photo_tags ADD COLUMN sidecar_of bigint REFERENCES photos (id) ON DELETE SET NULL;
CREATE INDEX photo_tags_sidecar_of_idx ON photo_tags (sidecar_of) WHERE sidecar_of IS NOT NULL;

-- +goose Down
ALTER TABLE photo_tags DROP COLUMN sidecar_of;
DROP TABLE photo_sidecars;
