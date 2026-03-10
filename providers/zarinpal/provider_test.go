package zarinpal_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/r6m/gopay"
	"github.com/r6m/gopay/providers/zarinpal"
)

func TestProviderCreateAndVerify(t *testing.T) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/request.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"authority":"A0001","fee":0},"errors":{}}`))
		case "/verify.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"code":100,"ref_id":"12345","card_pan":"6274******0000","fee":10},"errors":{}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := zarinpal.New("merchant-1", zarinpal.WithBaseURL(srv.URL))
	createOut, err := p.CreatePayment(context.Background(), gopay.CreatePaymentInput{
		Amount:      1000,
		CallbackURL: "https://example.com/callback",
		Description: "desc",
	})
	if err != nil {
		t.Fatalf("CreatePayment() error = %v", err)
	}
	if createOut.PaymentID != "A0001" {
		t.Fatalf("unexpected payment id: %s", createOut.PaymentID)
	}

	verifyOut, err := p.VerifyPayment(context.Background(), gopay.VerifyPaymentInput{
		PaymentID: "A0001",
		Amount:    1000,
	})
	if err != nil {
		t.Fatalf("VerifyPayment() error = %v", err)
	}
	if !verifyOut.Succeeded || verifyOut.TransactionID != "12345" {
		t.Fatalf("unexpected verify output: %+v", verifyOut)
	}
}

func TestProviderInvalidConfig(t *testing.T) {
	t.Helper()
	p := zarinpal.New("")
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
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"error":"boom"}`))
	}))
	defer srv.Close()

	p := zarinpal.New("merchant-1", zarinpal.WithBaseURL(srv.URL))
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
		_, _ = w.Write([]byte(`{"data":{"authority":"A0001","fee":0},"errors":{}}`))
	}))
	defer srv.Close()

	client := &http.Client{Timeout: 10 * time.Millisecond}
	p := zarinpal.New("merchant-1", zarinpal.WithBaseURL(srv.URL), zarinpal.WithHTTPClient(client))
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
		_, _ = w.Write([]byte(`{"data"`))
	}))
	defer srv.Close()

	p := zarinpal.New("merchant-1", zarinpal.WithBaseURL(srv.URL))
	_, err := p.CreatePayment(context.Background(), gopay.CreatePaymentInput{
		Amount:      1000,
		CallbackURL: "https://example.com/callback",
	})
	if !errors.Is(err, gopay.ErrUpstreamUnavailable) {
		t.Fatalf("expected ErrUpstreamUnavailable, got: %v", err)
	}
}
