-- +goose Up
-- +goose StatementBegin
ALTER TABLE media_file
  ADD COLUMN IF NOT EXISTS owner_user_id UUID REFERENCES users(id);

UPDATE media_file m
SET owner_user_id = u.id
FROM (SELECT id FROM users ORDER BY created_at ASC NULLS LAST, id ASC LIMIT 1) u
WHERE m.owner_user_id IS NULL;

DELETE FROM media_file WHERE owner_user_id IS NULL;

ALTER TABLE media_file
  ALTER COLUMN owner_user_id SET NOT NULL;

CREATE INDEX IF NOT EXISTS idx_media_file_owner ON media_file(owner_user_id);

ALTER TABLE subtitle_style
  ADD COLUMN IF NOT EXISTS owner_user_id UUID REFERENCES users(id);

UPDATE subtitle_style s
SET owner_user_id = u.id
FROM (SELECT id FROM users ORDER BY created_at ASC NULLS LAST, id ASC LIMIT 1) u
WHERE s.owner_user_id IS NULL;

DELETE FROM subtitle_style WHERE owner_user_id IS NULL;

ALTER TABLE subtitle_style
  ALTER COLUMN owner_user_id SET NOT NULL;

CREATE INDEX IF NOT EXISTS idx_subtitle_style_owner ON subtitle_style(owner_user_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_subtitle_style_owner;
ALTER TABLE subtitle_style DROP COLUMN IF EXISTS owner_user_id;

DROP INDEX IF EXISTS idx_media_file_owner;
ALTER TABLE media_file DROP COLUMN IF EXISTS owner_user_id;
-- +goose StatementEnd