-- +goose Up

-- The journal also holds what changes who has access or destroys data. Demo baseline restores
-- replay migrations while the schema stays, so each step can run again.
ALTER TABLE activity.events DROP CONSTRAINT IF EXISTS events_action_check;
ALTER TABLE activity.events ADD COLUMN IF NOT EXISTS object_id bigint;
ALTER TABLE activity.events ADD COLUMN IF NOT EXISTS detail text;

-- +goose Down
DELETE FROM activity.events WHERE action NOT IN ('login', 'upload');
ALTER TABLE activity.events DROP COLUMN IF EXISTS detail;
ALTER TABLE activity.events DROP COLUMN IF EXISTS object_id;
ALTER TABLE activity.events DROP CONSTRAINT IF EXISTS events_action_check;
ALTER TABLE activity.events ADD CONSTRAINT events_action_check CHECK (action IN ('login', 'upload'));
