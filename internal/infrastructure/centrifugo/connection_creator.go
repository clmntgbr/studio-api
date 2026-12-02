package centrifugo

import (
	"context"

	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"
	"go-api/internal/infrastructure/config"

	"github.com/google/uuid"
)

type ConnectionInfoCreator struct {
	env   *config.Config
	media domainmedia.ReadRepository
}

func NewConnectionInfoCreator(env *config.Config, media domainmedia.ReadRepository) *ConnectionInfoCreator {
	return &ConnectionInfoCreator{env: env, media: media}
}

func (c *ConnectionInfoCreator) CreateConnectionInfo(userID uuid.UUID, mediaID *uuid.UUID) (port.RealtimeConnection, error) {
	var extra []string
	if mediaID != nil {
		// ReadRepository.FindByID returns (nil, nil) when missing — not gorm.ErrRecordNotFound.
		view, err := c.media.FindByID(context.Background(), *mediaID, userID)
		if err != nil {
			return port.RealtimeConnection{}, err
		}
		if view == nil {
			return port.RealtimeConnection{}, domainmedia.ErrNotFound
		}
		extra = append(extra, MediaChannel(*mediaID))
	}

	info, err := NewConnectionInfo(c.env, userID, extra...)
	if err != nil {
		return port.RealtimeConnection{}, err
	}

	return port.RealtimeConnection{
		Token:   info.Token,
		Channel: info.Channel,
		WSURL:   info.WSURL,
	}, nil
}
