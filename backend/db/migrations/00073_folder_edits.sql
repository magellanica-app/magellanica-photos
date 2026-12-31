-- +goose Up

-- What users changed in the application on photos of library folders, for the program that works
-- in the folder, such as Lightroom, to take over. What the files themselves say is not here. A
-- row is for one file: an edit of a photo is written for the files hidden under it too. Readers
-- remember the last id they took, so rows of one owner are committed in the order of their ids,
-- see LockFolderEdits.
CREATE TABLE folder_edits (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner_id   bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    photo_id   bigint NOT NULL REFERENCES photos (id) ON DELETE CASCADE,
    kind       text NOT NULL CHECK (kind IN ('tag_added', 'tag_removed', 'description', 'deleted')),
    -- The name of the tag, as tags are renamed and deleted, or the new description.
    value      text,
    -- The description before the edit.
    previous   text,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT folder_edits_value CHECK ((value IS NULL) = (kind = 'deleted')),
    CONSTRAINT folder_edits_previous CHECK ((previous IS NULL) = (kind <> 'description'))
);
CREATE INDEX folder_edits_owner_idx ON folder_edits (owner_id, id);
CREATE INDEX folder_edits_photo_idx ON folder_edits (photo_id);

-- +goose Down
DROP TABLE folder_edits;
