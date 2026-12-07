package realtime

import (
	"context"
	"log/slog"

	"go-api/internal/application/messaging"
	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

// Publisher pushes domain events to the realtime transport. Event handlers own
// the decoding of their own payloads and delegate the delivery here, so the
// retry classification and logging stay identical across every entity.
type Publisher struct {
	transport port.RealtimePublisher
}

func NewPublisher(transport port.RealtimePublisher) *Publisher {
	return &Publisher{transport: transport}
}

// ToMembers delivers the event to an already-resolved set of members.
func (p *Publisher) ToMembers(
	ctx context.Context,
	entity string,
	action string,
	memberIDs []uuid.UUID,
	payload any,
) error {
	eventType := EventType(entity, action)
	for _, memberID := range memberIDs {
		if err := p.transport.PublishToUser(ctx, memberID, eventType, payload); err != nil {
			// Best-effort: never fail the domain event pipeline on realtime outages.
			slog.Warn("centrifugo publish failed", "type", eventType, "user_id", memberID, "err", err)
			continue
		}
		slog.Debug("centrifugo published", "type", eventType, "user_id", memberID)
	}
	return nil
}

// ToUsers delivers the event to each of the given users (raw UUID strings).
func (p *Publisher) ToUsers(
	ctx context.Context,
	entity string,
	action string,
	userIDsRaw []string,
	payload any,
) error {
	for _, userIDRaw := range userIDsRaw {
		if err := p.ToUser(ctx, entity, action, userIDRaw, payload); err != nil {
			return err
		}
	}
	return nil
}

// ToUser delivers the event to a single user.
func (p *Publisher) ToUser(
	ctx context.Context,
	entity string,
	action string,
	userIDRaw string,
	payload any,
) error {
	userID, err := uuid.Parse(userIDRaw)
	if err != nil {
		return messaging.NonRetryable(err)
	}

	eventType := EventType(entity, action)
	if err := p.transport.PublishToUser(ctx, userID, eventType, payload); err != nil {
		// Best-effort: never fail the domain event pipeline on realtime outages.
		slog.Warn("centrifugo publish failed", "type", eventType, "user_id", userIDRaw, "err", err)
		return nil
	}
	slog.Debug("centrifugo published", "type", eventType, "user_id", userIDRaw)
	return nil
}

// ToMedia delivers the event on media:{mediaId}.
func (p *Publisher) ToMedia(
	ctx context.Context,
	entity string,
	action string,
	mediaIDRaw string,
	payload any,
) error {
	mediaID, err := uuid.Parse(mediaIDRaw)
	if err != nil {
		return messaging.NonRetryable(err)
	}
	eventType := EventType(entity, action)
	if err := p.transport.PublishToMedia(ctx, mediaID, eventType, payload); err != nil {
		// Best-effort: never fail the domain event pipeline on realtime outages.
		slog.Warn("centrifugo publish failed", "type", eventType, "media_id", mediaIDRaw, "err", err)
		return nil
	}
	slog.Debug("centrifugo published", "type", eventType, "media_id", mediaIDRaw)
	return nil
}
