-- +goose Up

-- The folders each photo lies in: its library folder and every subfolder down to its file, as
-- paths relative to the folders mount. The hidden file of a pair, such as the RAW under its JPEG,
-- counts for the photo it is under.
CREATE VIEW photo_folders AS
SELECT DISTINCT d.owner_id,
       CASE WHEN EXISTS (SELECT 1 FROM photo_links l WHERE l.hidden_id = f.photo_id)
            THEN photo_top(f.photo_id) ELSE f.photo_id END::bigint AS photo_id,
       array_to_string(d.path || (string_to_array(f.path, '/'))[1:level], '/')::text AS folder
FROM library_folders d
JOIN photo_files f ON f.folder_id = d.id
CROSS JOIN LATERAL generate_series(0, cardinality(string_to_array(f.path, '/')) - 1) AS level
WHERE f.state = 'source' AND f.photo_id IS NOT NULL;

-- +goose Down
DROP VIEW photo_folders;
