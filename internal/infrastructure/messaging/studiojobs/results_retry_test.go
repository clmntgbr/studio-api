package studiojobs

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"go-api/internal/application/messaging"
	"go-api/internal/studio/joberr"

	amqp "github.com/rabbitmq/amqp091-go"
)

func TestClassifyDeliveryFailure(t *testing.T) {
	retryErr := messaging.Retryable(fmt.Errorf("db down"))
	permanent := fmt.Errorf("invalid payload")

	cases := []struct {
		name       string
		err        error
		attempts   int
		maxRetries int
		want       string
	}{
		{name: "permanent to dlq", err: permanent, attempts: 0, maxRetries: 3, want: "dlq"},
		{name: "retryable under cap", err: retryErr, attempts: 1, maxRetries: 3, want: "retry"},
		{name: "retryable at cap", err: retryErr, attempts: 3, maxRetries: 3, want: "dlq"},
		{name: "pipeline retryable", err: joberr.Retryable("X", "y"), attempts: 0, maxRetries: 3, want: "retry"},
		{name: "deadline", err: context.DeadlineExceeded, attempts: 0, maxRetries: 3, want: "retry"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := classifyDeliveryFailure(tc.err, tc.attempts, tc.maxRetries); got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

func TestRetryCountFromHeaders(t *testing.T) {
	h := amqp.Table{"x-retry-count": int32(2)}
	if got := retryCountFromHeaders(h); got != 2 {
		t.Fatalf("got %d want 2", got)
	}
	if retryCountFromHeaders(nil) != 0 {
		t.Fatal("nil headers should be zero")
	}
}

func TestIsResultsRetryable(t *testing.T) {
	if !isResultsRetryable(messaging.Retryable(errors.New("x"))) {
		t.Fatal("expected retryable")
	}
	if isResultsRetryable(errors.New("plain")) {
		t.Fatal("expected permanent")
	}
}
