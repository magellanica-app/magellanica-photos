-- +goose Up

-- A tag that leaves the files of a photo goes, whoever added it: what the files held before is in
-- photo_sidecars and photo_embedded, so whose a tag is no longer matters.
ALTER TABLE photo_tags DROP COLUMN sidecar_of;

-- +goose Down
ALTER TABLE photo_tags ADD COLUMN sidecar_of bigint REFERENCES photos (id) ON DELETE SET NULL;
CREATE INDEX photo_tags_sidecar_of_idx ON photo_tags (sidecar_of) WHERE sidecar_of IS NOT NULL;
