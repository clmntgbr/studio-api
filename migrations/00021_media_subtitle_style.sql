-- +goose Up
-- +goose StatementBegin
ALTER TABLE media_configuration
  ADD COLUMN IF NOT EXISTS subtitle_style_id UUID REFERENCES subtitle_style(id) ON DELETE SET NULL;

-- Global default karaoke style (used when burn is enabled without a linked style yet).
INSERT INTO subtitle_style (
  id, name, font_family, font_size, base_color, highlight_color, outline_color,
  outline_size, words_per_line, position, uppercase, settings
)
SELECT
  '01960000-0000-7000-8000-00000000c001'::uuid,
  'Default',
  'DejaVu Sans',
  64,
  '#FFFFFF',
  '#FFE600',
  '#000000',
  3,
  3,
  'bottom',
  true,
  '{"verticalPercent":88,"maxChars":28,"pauseBreakMs":350,"lastWordPadMs":120,"animation":"pop","marginV":80,"shadow":1}'::jsonb
WHERE NOT EXISTS (
  SELECT 1 FROM subtitle_style WHERE name = 'Default' LIMIT 1
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE media_configuration DROP COLUMN IF EXISTS subtitle_style_id;
-- +goose StatementEnd
