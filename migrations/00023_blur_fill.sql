-- +goose Up
-- +goose StatementBegin
ALTER TABLE media_configuration
  ADD COLUMN IF NOT EXISTS blur_fill BOOLEAN NOT NULL DEFAULT false;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE media_configuration
  DROP COLUMN IF EXISTS blur_fill;
-- +goose StatementEnd
