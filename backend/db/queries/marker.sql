-- A sample, spread over all of them, of the photos whose original the library stores. The server
-- looks for one of their files before it takes an unmarked folder for the library.
-- name: SampleStoredOriginals :many
SELECT owner_id, sha256, mime FROM photos
WHERE source_path IS NULL AND purged_at IS NULL
ORDER BY md5(id::text) LIMIT 200;
