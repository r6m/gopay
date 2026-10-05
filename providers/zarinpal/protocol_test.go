package zarinpal_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/r6m/gopay/v2"
	"github.com/r6m/gopay/v2/providers/zarinpal"
)

func TestCreateRequiresCode100AndAcceptsEmptyErrorShapes(t *testing.T) {
	for _, tc := range []struct {
		body string
		ok   bool
	}{
		{`{"data":{"authority":"a","code":100},"errors":[]}`, true},
		{`{"data":{"authority":"a","code":100},"errors":{}}`, true},
		{`{"data":{"authority":"a","code":100},"errors":null}`, true},
		{`{"data":{"authority":"a","code":101},"errors":[]}`, false},
		{`{"data":{"authority":"a"},"errors":[]}`, false},
		{`{"data":{"authority":"a","code":100},"errors":{"code":-1}}`, false},
	} {
		t.Run(tc.body, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(tc.body)) }))
			defer srv.Close()
			p := newProvider(t, "merchant", zarinpal.WithBaseURL(srv.URL))
			out, err := p.CreatePayment(context.Background(), gopay.CreateInput{AmountIRR: 1000, CallbackURL: "https://example.com/cb"})
			if tc.ok {
				if err != nil || out == nil {
					t.Fatalf("out=%+v err=%v", out, err)
				}
			} else if !errors.Is(err, gopay.ErrProviderRejected) {
				t.Fatalf("expected rejection got %v", err)
			}
		})
	}
}

func TestVerifyRejectsWrongAuthorityBeforeNetwork(t *testing.T) {
	p := newProvider(t, "merchant")
	_, err := p.VerifyPayment(context.Background(), gopay.Payment{Provider: "zarinpal", PaymentID: "original", AmountIRR: 1000}, gopay.Callback{PaymentID: "replacement", Status: gopay.CallbackPending})
	if !errors.Is(err, gopay.ErrInvalidRequest) {
		t.Fatalf("expected mismatch rejection: %v", err)
	}
}
