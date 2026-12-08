-- +goose Up
-- Standard (+9 dB) under-detects silences for typical speech; aggressive (+12 dB)
-- matches what users already switch to. New + existing factory-standard rows.
ALTER TABLE media_configuration
  ALTER COLUMN detection_level SET DEFAULT 'aggressive';

UPDATE media_configuration
SET detection_level = 'aggressive',
    updated_at = NOW()
WHERE detection_level = 'standard';

-- +goose Down
ALTER TABLE media_configuration
  ALTER COLUMN detection_level SET DEFAULT 'standard';
