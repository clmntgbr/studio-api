-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS render_batch (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  media_file_id UUID NOT NULL REFERENCES media_file(id) ON DELETE CASCADE,
  status step_status NOT NULL DEFAULT 'pending',
  progress NUMERIC(5,2) NOT NULL DEFAULT 0,
  error_message TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  started_at TIMESTAMPTZ,
  completed_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_render_batch_media_created
  ON render_batch (media_file_id, created_at DESC);

ALTER TABLE render ADD COLUMN IF NOT EXISTS batch_id UUID;

-- Legacy: one batch per existing encode row.
DO $$
DECLARE
  rec RECORD;
  new_id UUID;
BEGIN
  FOR rec IN
    SELECT id, media_file_id, status, progress, error_message, created_at, started_at, completed_at
    FROM render
    WHERE batch_id IS NULL
  LOOP
    new_id := gen_random_uuid();
    INSERT INTO render_batch (id, media_file_id, status, progress, error_message, created_at, started_at, completed_at)
    VALUES (
      new_id,
      rec.media_file_id,
      rec.status,
      rec.progress,
      rec.error_message,
      rec.created_at,
      rec.started_at,
      rec.completed_at
    );
    UPDATE render SET batch_id = new_id WHERE id = rec.id;
  END LOOP;
END $$;

ALTER TABLE render
  ALTER COLUMN batch_id SET NOT NULL;

ALTER TABLE render
  DROP CONSTRAINT IF EXISTS render_batch_id_fkey;
ALTER TABLE render
  ADD CONSTRAINT render_batch_id_fkey
  FOREIGN KEY (batch_id) REFERENCES render_batch(id) ON DELETE CASCADE;

CREATE INDEX IF NOT EXISTS idx_render_batch_id ON render (batch_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_render_batch_id;
ALTER TABLE render DROP CONSTRAINT IF EXISTS render_batch_id_fkey;
ALTER TABLE render DROP COLUMN IF EXISTS batch_id;
DROP INDEX IF EXISTS idx_render_batch_media_created;
DROP TABLE IF EXISTS render_batch;
-- +goose StatementEnd
