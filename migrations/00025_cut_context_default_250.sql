-- +goose Up
-- Cut context 5s was restoring almost every silence gap (net cut ≈ 0).
-- Default lead-in before the next keep is 250ms; existing rows keep their value
-- until the user changes settings (save rebuilds the timeline).
ALTER TABLE media_configuration
  ALTER COLUMN cut_context_ms SET DEFAULT 250;

UPDATE media_configuration
SET cut_context_ms = 250
WHERE cut_context_ms = 5000;

-- +goose Down
ALTER TABLE media_configuration
  ALTER COLUMN cut_context_ms SET DEFAULT 5000;
