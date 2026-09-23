package httpjson

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/r6m/gopay"
)

func TestScalarStringPreservesLargeID(t *testing.T) {
	got := ScalarString(json.RawMessage(`1234567890123456789`))
	if got != "1234567890123456789" {
		t.Fatalf("large ID changed: %q", got)
	}
}

func TestPostPreservesCallerCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err := Post(ctx, &http.Client{}, "https://example.com", nil, map[string]string{}, &struct{}{})
	if !errors.Is(err, context.Canceled) || errors.Is(err, gopay.ErrUpstreamUnavailable) {
		t.Fatalf("expected caller cancellation only, got %v", err)
	}
}
