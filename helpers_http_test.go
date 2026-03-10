package gopay_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/r6m/gopay"
)

type helperProvider struct {
	name string
}

func (p helperProvider) Name() string {
	return p.name
}

func (p helperProvider) CreatePayment(context.Context, gopay.CreatePaymentInput) (*gopay.CreatePaymentOutput, error) {
	return &gopay.CreatePaymentOutput{
		PaymentID:   "pid-1",
		RedirectURL: "https://gateway.test/pay/pid-1",
	}, nil
}

func (p helperProvider) VerifyPayment(_ context.Context, input gopay.VerifyPaymentInput) (*gopay.VerifyPaymentOutput, error) {
	if input.PaymentID == "" {
		return nil, gopay.NewProviderError(p.name, "verify_payment", "invalid_input", http.StatusBadRequest, gopay.ErrInvalidRequest)
	}
	return &gopay.VerifyPaymentOutput{
		Succeeded:     true,
		TransactionID: first(input.ReferenceID, "ref-1"),
		Raw:           input.Raw,
	}, nil
}

func first(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

var helperProviderSeq int64

func uniqueHTTPHelperProviderName(prefix string) string {
	id := atomic.AddInt64(&helperProviderSeq, 1)
	return fmt.Sprintf("%s-%d", prefix, id)
}

func TestStartHTTPRedirects(t *testing.T) {
	t.Helper()
	name := uniqueHTTPHelperProviderName("helper-start-http")
	gopay.UseProviders(helperProvider{name: name})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/start", nil)

	out, err := gopay.StartHTTP(context.Background(), rec, req, gopay.StartHTTPInput{
		ProviderName: name,
		Redirect:     true,
		Payment: gopay.CreatePaymentInput{
			Amount:      1000,
			CallbackURL: "https://merchant.test/callback",
		},
	})
	if err != nil {
		t.Fatalf("StartHTTP() error = %v", err)
	}
	if out.PaymentID != "pid-1" {
		t.Fatalf("unexpected payment id: %s", out.PaymentID)
	}
	if rec.Code != http.StatusFound {
		t.Fatalf("unexpected status code: %d", rec.Code)
	}
	if location := rec.Header().Get("Location"); location != out.RedirectURL {
		t.Fatalf("redirect location mismatch: got=%s want=%s", location, out.RedirectURL)
	}
}

func TestCompleteHTTPParsesCallback(t *testing.T) {
	t.Helper()
	name := uniqueHTTPHelperProviderName("helper-complete-http")
	gopay.UseProviders(helperProvider{name: name})

	req := httptest.NewRequest(http.MethodGet, "/callback?authority=AUTH-1&refid=REF-1&amount=1000&status=OK", nil)

	out, err := gopay.CompleteHTTP(context.Background(), req, gopay.CompleteHTTPInput{
		ProviderName: name,
	})
	if err != nil {
		t.Fatalf("CompleteHTTP() error = %v", err)
	}
	if !out.Succeeded || out.TransactionID != "REF-1" {
		t.Fatalf("unexpected output: %+v", out)
	}
	if out.Raw["status"] != "OK" {
		t.Fatalf("expected callback raw data, got: %+v", out.Raw)
	}
}

func TestStartHTTPProviderNotFound(t *testing.T) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/start", nil)

	_, err := gopay.StartHTTP(context.Background(), rec, req, gopay.StartHTTPInput{
		ProviderName: uniqueHTTPHelperProviderName("missing"),
		Payment: gopay.CreatePaymentInput{
			Amount:      1000,
			CallbackURL: "https://merchant.test/callback",
		},
	})
	if !errors.Is(err, gopay.ErrProviderNotFound) {
		t.Fatalf("expected ErrProviderNotFound, got: %v", err)
	}
}

func TestCompleteHTTPInvalidCallback(t *testing.T) {
	t.Helper()
	name := uniqueHTTPHelperProviderName("helper-invalid-callback-http")
	gopay.UseProviders(helperProvider{name: name})

	req := &http.Request{
		Method: "GET",
		URL:    &url.URL{RawQuery: "%zz"},
	}

	_, err := gopay.CompleteHTTP(context.Background(), req, gopay.CompleteHTTPInput{
		ProviderName: name,
	})
	if !errors.Is(err, gopay.ErrCallbackInvalid) {
		t.Fatalf("expected ErrCallbackInvalid, got: %v", err)
	}
}
