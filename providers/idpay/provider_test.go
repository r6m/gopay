package idpay_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/r6m/gopay/v2"
	"github.com/r6m/gopay/v2/providers/idpay"
)

func TestProviderCreateAndVerify(t *testing.T) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/payment":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"pid-1","link":"https://idpay.ir/p/pid-1"}`))
		case "/payment/verify":
			var body struct {
				ID      string `json:"id"`
				OrderID string `json:"order_id"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ID != "pid-1" || body.OrderID != "order-1" {
				t.Errorf("unexpected verify request: %+v, %v", body, err)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"pid-1","order_id":"order-1","amount":1000,"status":100,"track_id":"trk-1","payment":{"card_no":"6037********1234","fee":10}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := newProvider(t, "test-api-key", idpay.WithBaseURL(srv.URL))
	createOut, err := p.CreatePayment(context.Background(), gopay.CreateInput{
		AmountIRR:   1000,
		CallbackURL: "https://example.com/callback",
		OrderID:     "order-1",
		Description: "desc",
	})
	if err != nil {
		t.Fatalf("CreatePayment() error = %v", err)
	}
	if createOut.PaymentID != "pid-1" {
		t.Fatalf("unexpected payment id: %s", createOut.PaymentID)
	}

	verifyOut, err := p.VerifyPayment(context.Background(), gopay.Payment{Provider: "idpay",
		PaymentID: "pid-1",
		OrderID:   "order-1",
		AmountIRR: 1000,
	}, gopay.Callback{Status: gopay.CallbackPending, PaymentID: "pid-1", OrderID: "order-1", Reference: "12345"})
	if err != nil {
		t.Fatalf("VerifyPayment() error = %v", err)
	}
	if verifyOut.TransactionID != "trk-1" || verifyOut.AlreadyVerified {
		t.Fatalf("unexpected verify output: %+v", verifyOut)
	}
}

func TestProviderInvalidConfig(t *testing.T) {
	t.Helper()
	_, err := idpay.New("")
	if !errors.Is(err, gopay.ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig, got: %v", err)
	}
}

func TestVerifyRequiresPaymentAndOrderIDs(t *testing.T) {
	p := newProvider(t, "test-api-key")
	_, err := p.VerifyPayment(context.Background(), gopay.Payment{Provider: "idpay", PaymentID: "pid-1"}, gopay.Callback{Status: gopay.CallbackPending, PaymentID: "pid-1", OrderID: "order-1", Reference: "12345"})
	if !errors.Is(err, gopay.ErrInvalidRequest) {
		t.Fatalf("expected ErrInvalidRequest, got %v", err)
	}
}

func TestVerifyAlreadyVerified(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"pid-1","order_id":"order-1","amount":1000,"status":101,"track_id":1234567890123456789}`))
	}))
	defer srv.Close()
	p := newProvider(t, "test-api-key", idpay.WithBaseURL(srv.URL))
	out, err := p.VerifyPayment(context.Background(), gopay.Payment{Provider: "idpay", PaymentID: "pid-1", OrderID: "order-1", AmountIRR: 1000}, gopay.Callback{Status: gopay.CallbackPending, PaymentID: "pid-1", OrderID: "order-1", Reference: "12345"})
	if err != nil || !out.AlreadyVerified || out.TransactionID != "1234567890123456789" {
		t.Fatalf("unexpected repeat verification: out=%+v err=%v", out, err)
	}
}

func TestCreatePaymentRejectedByGateway(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"bad request"}`))
	}))
	defer srv.Close()
	p := newProvider(t, "test-api-key", idpay.WithBaseURL(srv.URL))
	_, err := p.CreatePayment(context.Background(), gopay.CreateInput{AmountIRR: 1000, CallbackURL: "https://example.com/callback", OrderID: "order-1"})
	if !errors.Is(err, gopay.ErrProviderRejected) {
		t.Fatalf("expected ErrProviderRejected, got %v", err)
	}
}

func TestProviderNon200MapsToUpstreamUnavailable(t *testing.T) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"boom"}`))
	}))
	defer srv.Close()

	p := newProvider(t, "test-api-key", idpay.WithBaseURL(srv.URL))
	_, err := p.CreatePayment(context.Background(), gopay.CreateInput{
		AmountIRR:   1000,
		CallbackURL: "https://example.com/callback",
		OrderID:     "order-1",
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
		_, _ = w.Write([]byte(`{"id":"pid-1","link":"https://idpay.ir/p/pid-1"}`))
	}))
	defer srv.Close()

	client := &http.Client{Timeout: 10 * time.Millisecond}
	p := newProvider(t, "test-api-key", idpay.WithBaseURL(srv.URL), idpay.WithHTTPClient(client))
	_, err := p.CreatePayment(context.Background(), gopay.CreateInput{
		AmountIRR:   1000,
		CallbackURL: "https://example.com/callback",
		OrderID:     "order-1",
	})
	if !errors.Is(err, gopay.ErrUpstreamUnavailable) {
		t.Fatalf("expected ErrUpstreamUnavailable, got: %v", err)
	}
}

func TestProviderInvalidPayloadMapsToUpstreamUnavailable(t *testing.T) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id"`))
	}))
	defer srv.Close()

	p := newProvider(t, "test-api-key", idpay.WithBaseURL(srv.URL))
	_, err := p.CreatePayment(context.Background(), gopay.CreateInput{
		AmountIRR:   1000,
		CallbackURL: "https://example.com/callback",
		OrderID:     "order-1",
	})
	if !errors.Is(err, gopay.ErrUpstreamUnavailable) {
		t.Fatalf("expected ErrUpstreamUnavailable, got: %v", err)
	}
}

func newProvider(t *testing.T, apiKey string, options ...idpay.Option) *idpay.Provider {
	t.Helper()
	p, err := idpay.New(apiKey, options...)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return p
}
