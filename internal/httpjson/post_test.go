package httpjson

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/r6m/gopay/v2"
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

func TestAPIRedirectsDoNotForwardCredentials(t *testing.T) {
	calls := 0
	redirected := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; w.WriteHeader(http.StatusOK) }))
	defer redirected.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, redirected.URL, http.StatusTemporaryRedirect)
	}))
	defer source.Close()
	headers := make(http.Header)
	headers.Set("X-API-KEY", "merchant-secret")
	var result map[string]any
	status, _, err := Post(context.Background(), source.Client(), source.URL, headers, map[string]string{}, &result)
	if err != nil || status != http.StatusTemporaryRedirect || calls != 0 {
		t.Fatalf("redirect followed: status=%d err=%v calls=%d", status, err, calls)
	}
}
