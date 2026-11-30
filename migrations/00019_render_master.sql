-- +goose Up
-- +goose StatementBegin
ALTER TABLE media_configuration
  ADD COLUMN IF NOT EXISTS render_master BOOLEAN NOT NULL DEFAULT true;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE media_configuration
  DROP COLUMN IF EXISTS render_master;
-- +goose StatementEnd
