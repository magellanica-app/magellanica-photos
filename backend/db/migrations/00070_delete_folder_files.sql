-- +goose Up

-- Since when deleting a photo for good also deletes its file in the folder; NULL while files are
-- never touched. The files of photos trashed before then are asked about apart, as those photos
-- were put there while the trash promised to leave the files alone.
ALTER TABLE library_folders ADD COLUMN delete_files_since timestamptz;

-- +goose Down
ALTER TABLE library_folders DROP COLUMN delete_files_since;
