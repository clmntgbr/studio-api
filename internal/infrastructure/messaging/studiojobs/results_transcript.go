package studiojobs

import (
	"context"
	"fmt"
	"time"

	transcriptcmd "go-api/internal/application/command/transcript"
	"go-api/internal/studio/envelope"

	"github.com/google/uuid"
)

// Results of the transcribe job.

type transcriptWordOut struct {
	Text          string   `json:"text"`
	SourceStartMs int64    `json:"sourceStartMs"`
	SourceEndMs   int64    `json:"sourceEndMs"`
	Confidence    *float64 `json:"confidence"`
	Speaker       *string  `json:"speaker"`
}

type transcriptOutput struct {
	WordsKey      string              `json:"wordsKey"`
	Language      string              `json:"language"`
	Text          string              `json:"text"`
	Provider      string              `json:"provider"`
	ProviderJobID string              `json:"providerJobId"`
	Words         []transcriptWordOut `json:"words"`
}

func (c *ResultsConsumer) onTranscribeSucceeded(ctx context.Context, msg *envelope.Message) error {
	mediaID, err := uuid.Parse(msg.CorrelationID)
	if err != nil {
		return fmt.Errorf("invalid correlationId: %w", err)
	}
	out, err := decodeResult[transcriptOutput](msg)
	if err != nil {
		return err
	}
	words := make([]transcriptcmd.WordInput, 0, len(out.Words))
	for _, w := range out.Words {
		words = append(words, transcriptcmd.WordInput{
			Text:          w.Text,
			SourceStartMs: w.SourceStartMs,
			SourceEndMs:   w.SourceEndMs,
			Confidence:    w.Confidence,
			Speaker:       w.Speaker,
		})
	}
	hCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	return c.applyTranscript.Handle(hCtx, transcriptcmd.ApplyResultCommand{
		MediaID:       mediaID,
		WordsKey:      out.WordsKey,
		Language:      out.Language,
		Text:          out.Text,
		Provider:      out.Provider,
		ProviderJobID: out.ProviderJobID,
		Words:         words,
	})
}
