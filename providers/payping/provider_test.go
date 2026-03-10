package payping_test

import (
	"context"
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
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"refid":"ref-1","cardno":"6274******0000","amount":1000}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := payping.New("test-token", payping.WithBaseURL(srv.URL))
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
		ReferenceID: "pay-token-1",
		Amount:      1000,
	})
	if err != nil {
		t.Fatalf("VerifyPayment() error = %v", err)
	}
	if !verifyOut.Succeeded || verifyOut.TransactionID != "ref-1" {
		t.Fatalf("unexpected verify output: %+v", verifyOut)
	}
}

func TestProviderInvalidConfig(t *testing.T) {
	t.Helper()
	p := payping.New("")
	_, err := p.CreatePayment(context.Background(), gopay.CreatePaymentInput{
		Amount:      1000,
		CallbackURL: "https://example.com/callback",
	})
	if !errors.Is(err, gopay.ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig, got: %v", err)
	}
}

func TestProviderNon200MapsToUpstreamUnavailable(t *testing.T) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"boom"}`))
	}))
	defer srv.Close()

	p := payping.New("token", payping.WithBaseURL(srv.URL))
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
	p := payping.New("token", payping.WithBaseURL(srv.URL), payping.WithHTTPClient(client))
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

	p := payping.New("token", payping.WithBaseURL(srv.URL))
	_, err := p.CreatePayment(context.Background(), gopay.CreatePaymentInput{
		Amount:      1000,
		CallbackURL: "https://example.com/callback",
	})
	if !errors.Is(err, gopay.ErrUpstreamUnavailable) {
		t.Fatalf("expected ErrUpstreamUnavailable, got: %v", err)
	}
}
