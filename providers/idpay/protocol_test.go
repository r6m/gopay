package idpay_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/r6m/gopay/v2"
	"github.com/r6m/gopay/v2/providers/idpay"
)

func TestVerifyChecksReturnedAmountAndIdentifiers(t *testing.T) {
	good := `{"status":100,"id":"p","order_id":"o","amount":"1000","track_id":12345}`
	for _, body := range []string{
		strings.Replace(good, `"amount":"1000"`, `"amount":"1001"`, 1),
		strings.Replace(good, `"id":"p"`, `"id":"another"`, 1),
		strings.Replace(good, `"order_id":"o"`, `"order_id":"another"`, 1),
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(body)) }))
		p := newProvider(t, "key", idpay.WithBaseURL(srv.URL))
		out, err := p.VerifyPayment(context.Background(), gopay.Payment{Provider: "idpay", PaymentID: "p", OrderID: "o", AmountIRR: 1000}, gopay.Callback{PaymentID: "p", OrderID: "o", Status: gopay.CallbackPending})
		srv.Close()
		if out != nil || !errors.Is(err, gopay.ErrVerificationFailed) {
			t.Fatalf("accepted mismatched response: out=%+v err=%v", out, err)
		}
	}
}

func TestParseCallbackRejectsUnknownStatus(t *testing.T) {
	p := newProvider(t, "key")
	_, err := p.ParseCallback(httptest.NewRequest(http.MethodGet, "https://example.com?id=p&order_id=o&status=4242", nil))
	if !errors.Is(err, gopay.ErrInvalidRequest) {
		t.Fatalf("accepted unknown status: %v", err)
	}
}
