package payping_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/r6m/gopay"
	"github.com/r6m/gopay/providers/payping"
)

func TestProviderCreateAndVerify(t *testing.T) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/pay":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":"pay-token-1"}`))
		case "/v2/pay/verify":
			var body struct {
				RefID  string `json:"refId"`
				Amount int64  `json:"amount"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.RefID != "pay-token-1" || body.Amount != 1000 {
				t.Errorf("unexpected verify request: %+v, %v", body, err)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"refid":"ref-1","cardno":"6274******0000","amount":1000}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := newProvider(t, "test-token", payping.WithBaseURL(srv.URL))
	createOut, err := p.CreatePayment(context.Background(), gopay.CreatePaymentInput{
		Amount:      1000,
		CallbackURL: "https://example.com/callback",
		OrderID:     "order-1",
		Description: "desc",
	})
	if err != nil {
		t.Fatalf("CreatePayment() error = %v", err)
	}
	if createOut.PaymentID != "pay-token-1" {
		t.Fatalf("unexpected payment id: %s", createOut.PaymentID)
	}

	verifyOut, err := p.VerifyPayment(context.Background(), gopay.VerifyPaymentInput{
		CallbackReference: "pay-token-1",
		Amount:            1000,
	})
	if err != nil {
		t.Fatalf("VerifyPayment() error = %v", err)
	}
	if verifyOut.TransactionID != "ref-1" {
		t.Fatalf("unexpected verify output: %+v", verifyOut)
	}
}

func TestProviderInvalidConfig(t *testing.T) {
	t.Helper()
	_, err := payping.New("")
	if !errors.Is(err, gopay.ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig, got: %v", err)
	}
}

func TestVerifyRequiresCallbackReferenceAndAmount(t *testing.T) {
	p := newProvider(t, "test-token")
	_, err := p.VerifyPayment(context.Background(), gopay.VerifyPaymentInput{PaymentID: "pay-token-1", Amount: 1000})
	if !errors.Is(err, gopay.ErrInvalidRequest) {
		t.Fatalf("expected ErrInvalidRequest, got %v", err)
	}
}

func TestProviderNon200MapsToUpstreamUnavailable(t *testing.T) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"boom"}`))
	}))
	defer srv.Close()

	p := newProvider(t, "token", payping.WithBaseURL(srv.URL))
	_, err := p.CreatePayment(context.Background(), gopay.CreatePaymentInput{
		Amount:      1000,
		CallbackURL: "https://example.com/callback",
	})
	if !errors.Is(err, gopay.ErrUpstreamUnavailable) {
		t.Fatalf("expected ErrUpstreamUnavailable, got: %v", err)
	}
}

func TestProviderTimeoutMapsToUpstreamUnavailable(t *testing.T) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":"pay-token-1"}`))
	}))
	defer srv.Close()

	client := &http.Client{Timeout: 10 * time.Millisecond}
	p := newProvider(t, "token", payping.WithBaseURL(srv.URL), payping.WithHTTPClient(client))
	_, err := p.CreatePayment(context.Background(), gopay.CreatePaymentInput{
		Amount:      1000,
		CallbackURL: "https://example.com/callback",
	})
	if !errors.Is(err, gopay.ErrUpstreamUnavailable) {
		t.Fatalf("expected ErrUpstreamUnavailable, got: %v", err)
	}
}

func TestProviderInvalidPayloadMapsToUpstreamUnavailable(t *testing.T) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code"`))
	}))
	defer srv.Close()

	p := newProvider(t, "token", payping.WithBaseURL(srv.URL))
	_, err := p.CreatePayment(context.Background(), gopay.CreatePaymentInput{
		Amount:      1000,
		CallbackURL: "https://example.com/callback",
	})
	if !errors.Is(err, gopay.ErrUpstreamUnavailable) {
		t.Fatalf("expected ErrUpstreamUnavailable, got: %v", err)
	}
}

func newProvider(t *testing.T, apiKey string, options ...payping.Option) *payping.Provider {
	t.Helper()
	p, err := payping.New(apiKey, options...)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return p
}
