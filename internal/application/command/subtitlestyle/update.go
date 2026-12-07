package subtitlestyle

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"go-api/internal/application/apperr"
	domainsubtitlestyle "go-api/internal/domain/subtitlestyle"

	"github.com/google/uuid"
)

type UpdateCommand struct {
	OwnerUserID    uuid.UUID
	ID             uuid.UUID
	Name           *string
	FontFamily     *string
	FontSize       *int
	BaseColor      *string
	HighlightColor *string
	OutlineColor   *string
	OutlineSize    *int
	WordsPerLine   *int
	Position       *string
	Uppercase      *bool
	Settings       json.RawMessage
}

type UpdateHandler struct {
	repo domainsubtitlestyle.WriteRepository
}

func NewUpdateHandler(repo domainsubtitlestyle.WriteRepository) *UpdateHandler {
	return &UpdateHandler{repo: repo}
}

func (h *UpdateHandler) Handle(ctx context.Context, cmd UpdateCommand) (*domainsubtitlestyle.Style, error) {
	s, err := h.repo.GetByIDForOwner(ctx, cmd.ID, cmd.OwnerUserID)
	if err != nil {
		return nil, err
	}
	if s == nil {
		return nil, domainsubtitlestyle.ErrNotFound
	}
	if cmd.Name != nil {
		if *cmd.Name == "" {
			return nil, apperr.Invalid("name is required")
		}
		s.Name = *cmd.Name
	}
	if cmd.FontFamily != nil {
		if strings.ContainsAny(*cmd.FontFamily, ",\r\n{}") {
			return nil, apperr.Invalid("fontFamily is invalid")
		}
		s.FontFamily = cmd.FontFamily
	}
	if cmd.FontSize != nil {
		s.FontSize = cmd.FontSize
	}
	if cmd.BaseColor != nil {
		s.BaseColor = cmd.BaseColor
	}
	if cmd.HighlightColor != nil {
		s.HighlightColor = cmd.HighlightColor
	}
	if cmd.OutlineColor != nil {
		s.OutlineColor = cmd.OutlineColor
	}
	if cmd.OutlineSize != nil {
		s.OutlineSize = cmd.OutlineSize
	}
	if cmd.WordsPerLine != nil {
		if *cmd.WordsPerLine < 2 || *cmd.WordsPerLine > 4 {
			return nil, apperr.Invalid("wordsPerLine must be between 2 and 4")
		}
		s.WordsPerLine = cmd.WordsPerLine
	}
	if cmd.Position != nil {
		switch *cmd.Position {
		case "top", "middle", "bottom":
			s.Position = cmd.Position
		default:
			return nil, apperr.Invalid("position must be top, middle or bottom")
		}
	}
	if cmd.Uppercase != nil {
		s.Uppercase = *cmd.Uppercase
	}
	if len(cmd.Settings) > 0 {
		s.Settings = cmd.Settings
	}
	if err := h.repo.Update(ctx, s); err != nil {
		return nil, fmt.Errorf("update subtitle style: %w", err)
	}
	return s, nil
}
