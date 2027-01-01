-- name: CreateLibraryFolder :one
INSERT INTO library_folders (path, owner_id, scan_interval)
VALUES (@path, @owner_id, @scan_interval)
RETURNING *;

-- name: GetLibraryFolder :one
SELECT * FROM library_folders WHERE id = @id;

-- name: ListLibraryFolders :many
SELECT * FROM library_folders ORDER BY path;

-- name: FinishLibraryScan :exec
UPDATE library_folders
SET last_scan_at = now(), last_result = sqlc.narg(last_result), last_error = sqlc.narg(last_error)
WHERE id = @id;

-- Folders whose interval since the last scan has passed.
-- One whose last scan left files that were too new is due at the next look, a minute later, rather
-- than after its interval.
-- name: ListLibraryFoldersDue :many
SELECT f.* FROM library_folders f
JOIN users u ON u.id = f.owner_id
WHERE (f.last_scan_at IS NULL OR f.last_scan_at + make_interval(secs => f.scan_interval) <= now()
    OR (f.last_error IS NULL AND (f.last_result->>'waiting')::int > 0 AND f.last_scan_at + interval '30 seconds' <= now()))
  -- A disabled user's folders are not read until the user is enabled again.
  AND NOT u.disabled
ORDER BY f.id;

-- name: SetLibraryFolderInterval :one
UPDATE library_folders SET scan_interval = @scan_interval WHERE id = @id RETURNING *;

-- Turning it on again while it is on keeps the time it was first turned on.
-- name: SetLibraryFolderDeleteFiles :one
UPDATE library_folders
SET delete_files_since = CASE WHEN @delete_files::boolean THEN coalesce(delete_files_since, now()) END
WHERE id = @id
RETURNING *;

-- name: DeleteLibraryFolder :exec
DELETE FROM library_folders WHERE id = @id;

-- Photos that are read from the folder and not deleted permanently.
-- name: CountLibraryFolderPhotos :one
SELECT count(*)
FROM photo_files f
JOIN photos p ON p.id = f.photo_id
WHERE f.folder_id = @folder_id AND f.state = 'source' AND p.purged_at IS NULL;

-- What each folder holds, for the administration page: photos read from it, files
-- that are away, and files skipped as duplicates. A RAW deleted from under its JPEG is neither.
-- name: SummarizeLibraryFolders :many
SELECT f.folder_id,
       count(*) FILTER (WHERE f.state = 'source' AND NOT f.gone)::bigint AS photos,
       count(*) FILTER (WHERE f.state = 'source' AND f.missing_since IS NOT NULL AND NOT f.gone)::bigint AS missing,
       count(*) FILTER (WHERE f.state = 'duplicate' AND NOT f.trashed_by_scan)::bigint AS duplicates,
       count(*) FILTER (WHERE f.state = 'unsupported')::bigint AS unsupported,
       count(*) FILTER (WHERE f.state = 'failed' OR f.problem IS NOT NULL)::bigint AS problems
FROM (
    SELECT pf.*, pf.missing_since IS NOT NULL
                 AND EXISTS (SELECT 1 FROM photo_links l WHERE l.hidden_id = pf.photo_id AND l.kind = 'raw') AS gone
    FROM photo_files pf
) f
GROUP BY f.folder_id;

-- name: ListPhotoFiles :many
SELECT * FROM photo_files WHERE folder_id = @folder_id ORDER BY path;

-- name: GetPhotoFileOfPhoto :one
SELECT * FROM photo_files WHERE photo_id = @photo_id AND state = 'source';

-- An empty event is not put into the history.
-- name: InsertPhotoFile :one
WITH noted AS (
    INSERT INTO library_file_events (folder_id, path, event, detail)
    SELECT @folder_id, @path, @event::text, sqlc.narg(detail) WHERE @event::text <> ''
)
INSERT INTO photo_files (folder_id, path, photo_id, state, size, mtime, detail, support_version)
VALUES (@folder_id, @path, @photo_id, @state, @size, @mtime, sqlc.narg(detail), @support_version)
RETURNING *;

-- A file that was away is back, or one that is still there is seen again.
-- name: SeePhotoFile :exec
WITH noted AS (
    INSERT INTO library_file_events (folder_id, path, event)
    SELECT f.folder_id, f.path, 'returned' FROM photo_files f WHERE f.id = @id AND f.missing_since IS NOT NULL
)
UPDATE photo_files
SET missed_scans = 0, missing_since = NULL, trashed_by_scan = false
WHERE photo_files.id = @id;

-- A moved or renamed file: the row takes the new path.
-- name: MovePhotoFile :exec
WITH noted AS (
    INSERT INTO library_file_events (folder_id, path, from_path, event)
    SELECT f.folder_id, @path, f.path, 'moved' FROM photo_files f WHERE f.id = @id
)
UPDATE photo_files
SET path = @path, size = @size, mtime = @mtime,
    missed_scans = 0, missing_since = NULL, trashed_by_scan = false
WHERE photo_files.id = @id;

-- Counts a scan that did not find the files. The row of a file that is back, and
-- one already marked missing, are left to SeePhotoFile and to MarkPhotoFilesMissing. A RAW
-- known to be gone from under its JPEG is not reported again.
-- name: MissPhotoFiles :many
UPDATE photo_files
SET missed_scans = missed_scans + 1
WHERE id = ANY (@ids::bigint[])
  AND NOT (missing_since IS NOT NULL
           AND EXISTS (SELECT 1 FROM photo_links l WHERE l.hidden_id = photo_files.photo_id AND l.kind = 'raw'))
RETURNING *;

-- name: MarkPhotoFilesMissing :exec
WITH noted AS (
    INSERT INTO library_file_events (folder_id, path, event)
    SELECT f.folder_id, f.path, 'missing' FROM photo_files f WHERE f.id = ANY (@ids::bigint[]) AND f.missing_since IS NULL
)
UPDATE photo_files
SET missing_since = now(), trashed_by_scan = @trashed_by_scan
WHERE photo_files.id = ANY (@ids::bigint[]) AND photo_files.missing_since IS NULL;

-- name: DeletePhotoFiles :exec
DELETE FROM photo_files WHERE id = ANY (@ids::bigint[]);

-- name: SetPhotoSourcePath :exec
UPDATE photos SET source_path = @source_path, updated_at = now() WHERE id = @id;

-- The file of a photo changed in place: the photo keeps its id, its albums, tags and
-- shares, and takes the new hash. Processing makes the rest again, so the photo
-- keeps what it shows until then.
-- name: ReplacePhotoFile :one
UPDATE photos
SET sha256 = @sha256,
    mime = @mime,
    size = @size,
    file_replaced = true,
    error = NULL,
    has_motion = false,
    video_copy = NULL,
    clean_video = NULL,
    updated_at = now()
WHERE id = @id AND purged_at IS NULL
RETURNING *;

-- name: ForgetPhotoEmbedding :exec
WITH embedding_removed AS (DELETE FROM photo_embeddings e WHERE e.photo_id = @id)
DELETE FROM photo_embedding_failures f WHERE f.photo_id = @id;

-- What processing compares with the previews it made before it saves them.
-- name: LockPhotoForPreviews :one
SELECT sha256, rotation, file_replaced, width, height, phash FROM photos WHERE id = @id FOR UPDATE;

-- name: ResetPhotoRotation :exec
UPDATE photos SET rotation = 0 WHERE id = @id;

-- The new file shows the same picture: its faces are looked for again and matched to the stored
-- ones, as after a turn.
-- name: KeepPhotoFaces :exec
UPDATE face_scans s SET sha256 = p.sha256, rescan = true
FROM photos p
WHERE p.id = @id AND s.photo_id = p.id;

-- name: ForgetPhotoFaces :exec
DELETE FROM face_scans WHERE photo_id = @photo_id;

-- The hash of the new previews is saved after them.
-- name: FinishPhotoReplacement :exec
UPDATE photos SET file_replaced = false, phash = NULL WHERE id = @id;

-- The scan looked at the file as it is now. A problem it found, or none, replaces the last one.
-- An empty event is not put into the history.
-- name: UpdatePhotoFileStat :exec
WITH noted AS (
    INSERT INTO library_file_events (folder_id, path, event, detail)
    SELECT f.folder_id, f.path, @event::text, sqlc.narg(detail) FROM photo_files f WHERE f.id = @id AND @event::text <> ''
)
UPDATE photo_files
SET size = @size, mtime = @mtime, problem = sqlc.narg(problem), detail = sqlc.narg(detail)
WHERE photo_files.id = @id;

-- A changed file that could not be read stays as it was, so that the next scan looks at it again.
-- The history tells the problem once.
-- name: SetPhotoFileProblem :exec
WITH noted AS (
    INSERT INTO library_file_events (folder_id, path, event, detail)
    SELECT f.folder_id, f.path, @problem, @detail FROM photo_files f
    WHERE f.id = @id AND (f.problem IS DISTINCT FROM @problem OR f.detail IS DISTINCT FROM @detail)
)
UPDATE photo_files SET problem = @problem, detail = @detail WHERE photo_files.id = @id;

-- The copies of the files of some photos that the scans skipped as duplicates, with the folder each lies in.
-- name: ListDuplicateFilesOfPhotos :many
SELECT f.*, l.path AS folder_path
FROM photo_files f
JOIN library_folders l ON l.id = f.folder_id
WHERE f.photo_id = ANY (@photo_ids::bigint[]) AND f.state = 'duplicate'
ORDER BY f.id;

-- A copy takes over as the photo's file, once the file it was a copy of is gone.
-- from_path is where that file was, if in the same folder.
-- name: PromotePhotoFile :exec
WITH noted AS (
    INSERT INTO library_file_events (folder_id, path, from_path, event)
    SELECT f.folder_id, f.path, sqlc.narg(from_path), CASE WHEN sqlc.narg(from_path)::text IS NULL THEN 'added' ELSE 'moved' END
    FROM photo_files f WHERE f.id = @id
)
UPDATE photo_files
SET state = 'source', missed_scans = 0, missing_since = NULL, trashed_by_scan = false
WHERE photo_files.id = @id;

-- The files of a folder to look at on the page: those with a problem, the duplicates that were skipped
-- (with their photo, and whether it is deleted permanently), or the files that are not supported.
-- name: ListLibraryFiles :many
SELECT f.path, f.state, f.problem, f.detail, f.photo_id, (p.purged_at IS NOT NULL)::boolean AS purged
FROM photo_files f
LEFT JOIN photos p ON p.id = f.photo_id
WHERE f.folder_id = @folder_id
  AND CASE @kind::text
        WHEN 'problems' THEN f.state = 'failed' OR f.problem IS NOT NULL
        WHEN 'duplicates' THEN f.state = 'duplicate' AND NOT f.trashed_by_scan
        WHEN 'unsupported' THEN f.state = 'unsupported'
        ELSE false
      END
ORDER BY f.path
LIMIT @max_rows;

-- The history of a folder, newest first, a page at a time.
-- name: ListLibraryFileEvents :many
SELECT id, occurred_at, path, from_path, event, detail
FROM library_file_events
WHERE folder_id = @folder_id AND id < @before
  AND (sqlc.narg(since)::timestamptz IS NULL OR occurred_at >= sqlc.narg(since))
  AND (sqlc.narg(until)::timestamptz IS NULL OR occurred_at < sqlc.narg(until))
ORDER BY id DESC
LIMIT @row_limit;

-- name: ClearLibraryFileEvents :exec
DELETE FROM library_file_events WHERE folder_id = @folder_id;

-- name: AddLibraryFileEvent :exec
INSERT INTO library_file_events (folder_id, path, event) VALUES (@folder_id, @path, @event);

-- Files that are no longer there, before their rows go. One known to be missing was told already.
-- name: AddLibraryFilesGone :exec
INSERT INTO library_file_events (folder_id, path, event)
SELECT folder_id, path, @event::text FROM photo_files
WHERE id = ANY (@ids::bigint[]) AND missing_since IS NULL
ORDER BY path;

-- A photo that is now stored in the library no longer has a source in a library folder. If a
-- scan put it in the trash, the row stays as that of a duplicate, so that the scan brings the
-- photo back when the file returns.
-- name: ForgetSourceOfPhoto :exec
WITH file_kept AS (
    UPDATE photo_files SET state = 'duplicate', missed_scans = 0, missing_since = NULL, problem = NULL, detail = NULL
    WHERE photo_id = @photo_id AND state = 'source' AND trashed_by_scan
), file_removed AS (DELETE FROM photo_files WHERE photo_id = @photo_id AND state = 'source' AND NOT trashed_by_scan)
UPDATE photos p SET source_path = NULL, updated_at = now() WHERE p.id = @photo_id;

-- The photos stored in the library that a folder's duplicates repeat, for the scan to see
-- whether their originals are still there.
-- name: ListDuplicatedOriginals :many
SELECT p.id, p.owner_id, p.sha256, p.mime, p.size, p.damaged_at
FROM photo_files f
JOIN photos p ON p.id = f.photo_id
WHERE f.folder_id = @folder_id AND f.state = 'duplicate' AND p.source_path IS NULL AND p.purged_at IS NULL;

-- The library folder files of photos in the trash: of each photo asked for, its own and those of
-- the versions hidden under it, and the copies that scans skipped. A photo asked for is skipped if
-- it is not the owner's, not in the trash or hidden under another.
-- name: ListFolderFilesOfTrashed :many
WITH RECURSIVE chain AS (
    SELECT p.id AS top_id, p.id, p.deleted_at AS trashed_at
    FROM photos p
    WHERE p.id = ANY (@ids::bigint[]) AND p.owner_id = @owner_id
      AND p.deleted_at IS NOT NULL AND p.purged_at IS NULL
      AND NOT EXISTS (SELECT 1 FROM photo_links l WHERE l.hidden_id = p.id)
    UNION
    SELECT c.top_id, l.hidden_id, c.trashed_at FROM photo_links l JOIN chain c ON l.shown_id = c.id
)
SELECT c.top_id::bigint AS top_id, sqlc.embed(f), d.path AS folder_path,
       (d.delete_files_since IS NOT NULL)::boolean AS delete_files,
       coalesce(c.trashed_at < d.delete_files_since, false)::boolean AS earlier
FROM chain c
JOIN photos p ON p.id = c.id
JOIN photo_files f ON f.photo_id = c.id
JOIN library_folders d ON d.id = f.folder_id
WHERE p.purged_at IS NULL AND (f.state = 'source' OR f.state = 'duplicate' AND NOT f.trashed_by_scan)
ORDER BY f.state DESC, f.id;

-- Photos read from a folder, for removing it. Those deleted permanently stay known, so that adding
-- the folder again does not bring them back.
-- name: ListPhotosOfFolder :many
SELECT sqlc.embed(f)
FROM photo_files f
JOIN photos p ON p.id = f.photo_id
WHERE f.folder_id = @folder_id AND f.state = 'source' AND p.purged_at IS NULL
ORDER BY f.id
LIMIT @max_rows;

-- Prepares a photo to be forgotten alone: nothing goes with it that was hidden under it or that it
-- was hidden under.
-- name: SetPhotoApart :exec
WITH unlinked AS (DELETE FROM photo_links l WHERE l.shown_id = @id OR l.hidden_id = @id)
UPDATE photos SET deleted_at = coalesce(deleted_at, now()), updated_at = now() WHERE id = @id;

-- Whether a photo was deleted permanently and the scans found its file gone, with no copy left in a
-- library folder. There is nothing to keep out then, and the same file is a new photo.
-- name: IsPurgedPhotoGone :one
SELECT (EXISTS (SELECT 1 FROM photos p WHERE p.id = @photo_id::bigint AND p.purged_at IS NOT NULL)
   AND EXISTS (SELECT 1 FROM photo_files f WHERE f.photo_id = @photo_id AND f.state = 'source' AND f.missing_since IS NOT NULL)
   AND NOT EXISTS (SELECT 1 FROM photo_files f WHERE f.photo_id = @photo_id AND f.missing_since IS NULL))::boolean;

-- Files tied to a photo that is forgotten would be known to the scans and never come in again.
-- name: ForgetFilesOfPhoto :exec
DELETE FROM photo_files WHERE photo_id = @photo_id::bigint;
