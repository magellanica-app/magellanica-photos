-- A sample, spread over all of them, of the photos whose original the library stores. The server
-- looks for one of their files before it takes an unmarked folder for the library.
-- name: SampleStoredOriginals :many
SELECT owner_id, sha256, mime FROM photos
WHERE source_path IS NULL AND purged_at IS NULL
ORDER BY md5(id::text) LIMIT 200;

-- The stored originals in the order of the photos, a batch at a time, to verify their content.
-- name: ListStoredOriginals :many
SELECT id, owner_id, sha256, mime, original_name FROM photos
WHERE source_path IS NULL AND purged_at IS NULL AND id > @after
ORDER BY id LIMIT 500;

-- The hash guards against marking a photo whose file was changed while it was read.
-- name: SetPhotoDamaged :exec
UPDATE photos SET damaged_at = CASE WHEN @damaged::boolean THEN coalesce(damaged_at, now()) END
WHERE id = @id AND sha256 = @sha256 AND (damaged_at IS NOT NULL) <> @damaged::boolean;
