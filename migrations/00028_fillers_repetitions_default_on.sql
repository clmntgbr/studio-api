-- +goose Up
-- Cutflow-like edit: detect fillers / repetitions by default (docs/docs.md).
ALTER TABLE media_configuration
  ALTER COLUMN fillers_enabled SET DEFAULT TRUE,
  ALTER COLUMN repetitions_enabled SET DEFAULT TRUE;

UPDATE media_configuration
SET
  fillers_enabled = TRUE,
  repetitions_enabled = TRUE,
  updated_at = NOW()
WHERE fillers_enabled = FALSE
   OR repetitions_enabled = FALSE;

-- +goose Down
ALTER TABLE media_configuration
  ALTER COLUMN fillers_enabled SET DEFAULT FALSE,
  ALTER COLUMN repetitions_enabled SET DEFAULT FALSE;

UPDATE media_configuration
SET
  fillers_enabled = FALSE,
  repetitions_enabled = FALSE,
  updated_at = NOW()
WHERE fillers_enabled = TRUE
   OR repetitions_enabled = TRUE;
