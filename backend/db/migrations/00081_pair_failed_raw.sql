-- +goose Up

-- A RAW that could not be decoded is paired with its JPEG too, see ListRAWVersionCandidates.
DROP INDEX photos_raw_pair_name;
CREATE INDEX photos_raw_pair_name ON photos (owner_id, (lower(regexp_replace(original_name, '\.[^.]+$', ''))))
WHERE mime IN ('image/jpeg', 'image/x-nikon-nef', 'image/x-nikon-nrw', 'image/x-canon-cr2', 'image/x-canon-cr3',
                    'image/x-sony-arw', 'image/x-adobe-dng', 'image/x-fuji-raf', 'image/x-olympus-orf',
                    'image/x-panasonic-rw2', 'image/x-pentax-pef', 'image/x-samsung-srw',
                    'image/x-phaseone-iiq')
  AND status IN ('ready', 'failed') AND deleted_at IS NULL;

-- +goose Down
DROP INDEX photos_raw_pair_name;
CREATE INDEX photos_raw_pair_name ON photos (owner_id, (lower(regexp_replace(original_name, '\.[^.]+$', ''))))
WHERE mime IN ('image/jpeg', 'image/x-nikon-nef', 'image/x-nikon-nrw', 'image/x-canon-cr2', 'image/x-canon-cr3',
                    'image/x-sony-arw', 'image/x-adobe-dng', 'image/x-fuji-raf', 'image/x-olympus-orf',
                    'image/x-panasonic-rw2', 'image/x-pentax-pef', 'image/x-samsung-srw',
                    'image/x-phaseone-iiq')
  AND status = 'ready' AND deleted_at IS NULL;
