-- +goose Up
-- Align silence defaults with Cutflow: 50/200 padding, 300ms filters,
-- four detection levels (very_aggressive), keep aggressive as default.
ALTER TABLE media_configuration
  ALTER COLUMN detection_level TYPE VARCHAR(20),
  ALTER COLUMN padding_before_ms SET DEFAULT 50,
  ALTER COLUMN padding_after_ms SET DEFAULT 200,
  ALTER COLUMN silence_min_duration_ms SET DEFAULT 300,
  ALTER COLUMN speech_min_duration_ms SET DEFAULT 300;

-- Rows still on the previous factory defaults (00007 + 00009).
UPDATE media_configuration
SET
  padding_before_ms = 50,
  silence_min_duration_ms = 300,
  speech_min_duration_ms = 300,
  updated_at = NOW()
WHERE padding_before_ms = 120
  AND silence_min_duration_ms = 700
  AND speech_min_duration_ms = 800;

-- +goose Down
UPDATE media_configuration
SET detection_level = 'aggressive'
WHERE detection_level = 'very_aggressive';

ALTER TABLE media_configuration
  ALTER COLUMN detection_level TYPE VARCHAR(12),
  ALTER COLUMN padding_before_ms SET DEFAULT 120,
  ALTER COLUMN padding_after_ms SET DEFAULT 200,
  ALTER COLUMN silence_min_duration_ms SET DEFAULT 700,
  ALTER COLUMN speech_min_duration_ms SET DEFAULT 800;
