-- +goose Up

-- Where the owner wants faces: everywhere, or only in the photos of the
-- albums they mark. Faces found elsewhere are kept and hidden.
ALTER TABLE users ADD COLUMN faces_in_albums_only boolean NOT NULL DEFAULT false;
ALTER TABLE albums ADD COLUMN find_faces boolean NOT NULL DEFAULT false;

-- Keep the last condition in step with faceScanEligible in internal/ml.
CREATE OR REPLACE VIEW visible_photo_faces AS
SELECT f.id, f.photo_id, f.person_id, f.box, f.embedding, p.owner_id, s.model
FROM photo_faces f
JOIN face_scans s ON s.photo_id = f.photo_id
JOIN photos p ON p.id = f.photo_id AND p.sha256 = s.sha256
JOIN users u ON u.id = p.owner_id
WHERE p.status = 'ready' AND p.deleted_at IS NULL AND p.purged_at IS NULL
AND NOT EXISTS (SELECT FROM photo_links l WHERE l.hidden_id = p.id)
-- A join, as a second subquery here made the list of people several times slower.
AND (NOT u.faces_in_albums_only
    OR EXISTS (SELECT FROM album_photos ap JOIN albums a ON a.id = ap.album_id
        WHERE ap.photo_id = p.id AND a.owner_id = p.owner_id AND a.find_faces));

-- +goose Down
CREATE OR REPLACE VIEW visible_photo_faces AS
SELECT f.id, f.photo_id, f.person_id, f.box, f.embedding, p.owner_id, s.model
FROM photo_faces f
JOIN face_scans s ON s.photo_id = f.photo_id
JOIN photos p ON p.id = f.photo_id AND p.sha256 = s.sha256
WHERE p.status = 'ready' AND p.deleted_at IS NULL AND p.purged_at IS NULL
AND NOT EXISTS (SELECT FROM photo_links l WHERE l.hidden_id = p.id);
ALTER TABLE albums DROP COLUMN find_faces;
ALTER TABLE users DROP COLUMN faces_in_albums_only;
