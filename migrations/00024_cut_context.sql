-- +goose Up
-- +goose StatementBegin
ALTER TABLE media_configuration
  ADD COLUMN IF NOT EXISTS cut_context_ms INTEGER NOT NULL DEFAULT 5000;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE media_configuration
  DROP COLUMN IF EXISTS cut_context_ms;
-- +goose StatementEnd
