package payping_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/r6m/gopay/v2"
	"github.com/r6m/gopay/v2/providers/payping"
)

func TestProviderCreateAndVerify(t *testing.T) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v3/pay":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"paymentCode":"pay-token-1","url":"https://example.com/pay","amount":100}`))
		case "/v3/pay/verify":
			var body struct {
				RefID  int64 `json:"paymentRefId"`
				Amount int64 `json:"amount"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.RefID != 12345 || body.Amount != 100 {
				t.Errorf("unexpected verify request: %+v, %v", body, err)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"paymentRefId":12345,"code":"pay-token-1","clientRefId":"order-1","cardNumber":"6274******0000","amount":100}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := newProvider(t, "test-token", payping.WithBaseURL(srv.URL))
	createOut, err := p.CreatePayment(context.Background(), gopay.CreateInput{
		AmountIRR:   1000,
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

	verifyOut, err := p.VerifyPayment(context.Background(), gopay.Payment{Provider: "payping",
		PaymentID: "pay-token-1", OrderID: "order-1",
		AmountIRR: 1000,
	}, gopay.Callback{Status: gopay.CallbackPending, PaymentID: "pay-token-1", OrderID: "order-1", Reference: "12345"})
	if err != nil {
		t.Fatalf("VerifyPayment() error = %v", err)
	}
	if verifyOut.TransactionID != "12345" {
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
	_, err := p.VerifyPayment(context.Background(), gopay.Payment{Provider: "payping", PaymentID: "pay-token-1", AmountIRR: 1000}, gopay.Callback{Status: gopay.CallbackPending, PaymentID: "pay-token-1", OrderID: "order-1", Reference: "12345"})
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
	_, err := p.CreatePayment(context.Background(), gopay.CreateInput{
		AmountIRR:   1000,
		CallbackURL: "https://example.com/callback", OrderID: "order-1",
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
		_, _ = w.Write([]byte(`{"paymentCode":"pay-token-1","url":"https://example.com/pay","amount":100}`))
	}))
	defer srv.Close()

	client := &http.Client{Timeout: 10 * time.Millisecond}
	p := newProvider(t, "token", payping.WithBaseURL(srv.URL), payping.WithHTTPClient(client))
	_, err := p.CreatePayment(context.Background(), gopay.CreateInput{
		AmountIRR:   1000,
		CallbackURL: "https://example.com/callback", OrderID: "order-1",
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
	_, err := p.CreatePayment(context.Background(), gopay.CreateInput{
		AmountIRR:   1000,
		CallbackURL: "https://example.com/callback", OrderID: "order-1",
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
