package zarinpal_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/r6m/gopay/v2"
	"github.com/r6m/gopay/v2/providers/zarinpal"
)

func TestProviderCreateAndVerify(t *testing.T) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/request.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"authority":"A0001","code":100,"fee":0},"errors":{}}`))
		case "/verify.json":
			var body struct {
				Authority string `json:"authority"`
				Amount    int64  `json:"amount"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Authority != "A0001" || body.Amount != 1000 {
				t.Errorf("unexpected verify request: %+v, %v", body, err)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"code":100,"ref_id":"12345","card_pan":"6274******0000","fee":10},"errors":{}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := newProvider(t, "merchant-1", zarinpal.WithBaseURL(srv.URL))
	createOut, err := p.CreatePayment(context.Background(), gopay.CreateInput{
		AmountIRR:   1000,
		CallbackURL: "https://example.com/callback",
		Description: "desc",
	})
	if err != nil {
		t.Fatalf("CreatePayment() error = %v", err)
	}
	if createOut.PaymentID != "A0001" {
		t.Fatalf("unexpected payment id: %s", createOut.PaymentID)
	}

	verifyOut, err := p.VerifyPayment(context.Background(), gopay.Payment{Provider: "zarinpal",
		PaymentID: "A0001",
		AmountIRR: 1000,
	}, gopay.Callback{Status: gopay.CallbackPending, PaymentID: "A0001", OrderID: "order-1", Reference: "12345"})
	if err != nil {
		t.Fatalf("VerifyPayment() error = %v", err)
	}
	if verifyOut.TransactionID != "12345" || verifyOut.AlreadyVerified {
		t.Fatalf("unexpected verify output: %+v", verifyOut)
	}
}

func TestProviderInvalidConfig(t *testing.T) {
	t.Helper()
	_, err := zarinpal.New("")
	if !errors.Is(err, gopay.ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig, got: %v", err)
	}
}

func TestVerifyRequiresPaymentIDAndAmount(t *testing.T) {
	p := newProvider(t, "merchant-1")
	_, err := p.VerifyPayment(context.Background(), gopay.Payment{Provider: "zarinpal", PaymentID: "A0001"}, gopay.Callback{Status: gopay.CallbackPending, PaymentID: "A0001", OrderID: "order-1", Reference: "12345"})
	if !errors.Is(err, gopay.ErrInvalidRequest) {
		t.Fatalf("expected ErrInvalidRequest, got %v", err)
	}
}

func TestVerifyAlreadyVerified(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"code":101,"ref_id":12345},"errors":{}}`))
	}))
	defer srv.Close()
	p := newProvider(t, "merchant-1", zarinpal.WithBaseURL(srv.URL))
	out, err := p.VerifyPayment(context.Background(), gopay.Payment{Provider: "zarinpal", PaymentID: "A0001", AmountIRR: 1000}, gopay.Callback{Status: gopay.CallbackPending, PaymentID: "A0001", OrderID: "order-1", Reference: "12345"})
	if err != nil || !out.AlreadyVerified || out.TransactionID != "12345" {
		t.Fatalf("unexpected repeat verification: out=%+v err=%v", out, err)
	}
}

func TestProviderNon200MapsToUpstreamUnavailable(t *testing.T) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"error":"boom"}`))
	}))
	defer srv.Close()

	p := newProvider(t, "merchant-1", zarinpal.WithBaseURL(srv.URL))
	_, err := p.CreatePayment(context.Background(), gopay.CreateInput{
		AmountIRR:   1000,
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
		_, _ = w.Write([]byte(`{"data":{"authority":"A0001","code":100,"fee":0},"errors":{}}`))
	}))
	defer srv.Close()

	client := &http.Client{Timeout: 10 * time.Millisecond}
	p := newProvider(t, "merchant-1", zarinpal.WithBaseURL(srv.URL), zarinpal.WithHTTPClient(client))
	_, err := p.CreatePayment(context.Background(), gopay.CreateInput{
		AmountIRR:   1000,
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
		_, _ = w.Write([]byte(`{"data"`))
	}))
	defer srv.Close()

	p := newProvider(t, "merchant-1", zarinpal.WithBaseURL(srv.URL))
	_, err := p.CreatePayment(context.Background(), gopay.CreateInput{
		AmountIRR:   1000,
		CallbackURL: "https://example.com/callback",
	})
	if !errors.Is(err, gopay.ErrUpstreamUnavailable) {
		t.Fatalf("expected ErrUpstreamUnavailable, got: %v", err)
	}
}

func newProvider(t *testing.T, merchantID string, options ...zarinpal.Option) *zarinpal.Provider {
	t.Helper()
	p, err := zarinpal.New(merchantID, options...)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return p
}
