package payping_test

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/r6m/gopay/v2"
	"github.com/r6m/gopay/v2/providers/payping"
)

func TestV3VerifyCorrelatesSavedPayment(t *testing.T) {
	valid := `{"amount":100,"clientRefId":"order-1","code":"payment-1","paymentRefId":12345,"businessWage":2}`
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   error
		repeat bool
	}{
		{"confirmed", 200, valid, nil, false},
		{"already verified", 409, `{"metaData":{"code":110,"message":` + valid + `}}`, nil, true},
		{"different code", 200, strings.Replace(valid, "payment-1", "payment-2", 1), gopay.ErrVerificationFailed, false},
		{"different order", 200, strings.Replace(valid, "order-1", "order-2", 1), gopay.ErrVerificationFailed, false},
		{"different amount", 200, strings.Replace(valid, `"amount":100`, `"amount":101`, 1), gopay.ErrVerificationFailed, false},
		{"different reference", 200, strings.Replace(valid, "12345", "12346", 1), gopay.ErrVerificationFailed, false},
		{"repeat different code", 409, `{"metaData":{"code":110,"message":` + strings.Replace(valid, "payment-1", "payment-2", 1) + `}}`, gopay.ErrVerificationFailed, false},
		{"other conflict", 409, `{"metaData":{"code":111}}`, gopay.ErrVerificationFailed, false},
		{"processing", 202, "", gopay.ErrUpstreamUnavailable, false},
		{"processing gateway", 502, "", gopay.ErrUpstreamUnavailable, false},
		{"malformed", 200, "", gopay.ErrUpstreamUnavailable, false},
		{"overflow fee", 200, strings.Replace(valid, `"businessWage":2`, `"businessWage":9223372036854775807`, 1), gopay.ErrUpstreamUnavailable, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			p := newProvider(t, "key", payping.WithBaseURL(srv.URL))
			out, err := p.VerifyPayment(context.Background(), gopay.Payment{Provider: "payping", PaymentID: "payment-1", OrderID: "order-1", AmountIRR: 1000}, gopay.Callback{PaymentID: "payment-1", OrderID: "order-1", Reference: "12345", Status: gopay.CallbackPending})
			if tc.want != nil {
				if !errors.Is(err, tc.want) {
					t.Fatalf("error %v want %v", err, tc.want)
				}
				if out != nil {
					t.Fatal("error returned confirmation")
				}
				return
			}
			if err != nil || out.AlreadyVerified != tc.repeat || out.TransactionID != "12345" || out.FeeIRR != 20 {
				t.Fatalf("out=%+v error=%v", out, err)
			}
		})
	}
}

func TestRejectInexactOrOverflowAmountBeforeNetwork(t *testing.T) {
	p := newProvider(t, "key")
	for _, amount := range []int64{1, 1001, math.MaxInt64, (math.MaxInt32 + 1) * 10} {
		_, err := p.CreatePayment(context.Background(), gopay.CreateInput{AmountIRR: amount, OrderID: "order", CallbackURL: "https://example.com/callback"})
		if !errors.Is(err, gopay.ErrInvalidRequest) {
			t.Fatalf("amount %d: %v", amount, err)
		}
	}
}

func TestV3ParseCallback(t *testing.T) {
	p := newProvider(t, "key")
	for _, tc := range []struct {
		form    url.Values
		want    gopay.CallbackStatus
		invalid bool
	}{
		{url.Values{"status": {"1"}, "data": {`{"paymentCode":"p","clientRefId":"o","paymentRefId":1234567890123456789}`}}, gopay.CallbackPending, false},
		{url.Values{"status": {"0"}, "data": {`{"paymentCode":"p","clientRefId":"o"}`}}, gopay.CallbackCanceled, false},
		{url.Values{"Status": {"-1"}}, gopay.CallbackCanceled, false},
		{url.Values{"Status": {"1"}, "PaymentRefId": {"12345"}}, gopay.CallbackPending, false},
		{url.Values{"status": {"1"}, "data": {`{"paymentRefId":123.1}`}}, "", true},
		{url.Values{"status": {"1"}, "data": {`{"paymentRefId":0}`}}, "", true},
		{url.Values{"status": {"1"}, "data": {`{`}}, "", true},
		{url.Values{"status": {"42"}}, "", true},
	} {
		r := httptest.NewRequest(http.MethodPost, "https://example.com/callback", strings.NewReader(tc.form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		cb, err := p.ParseCallback(r)
		if tc.invalid {
			if !errors.Is(err, gopay.ErrInvalidRequest) {
				t.Fatalf("accepted invalid callback %+v: %v", cb, err)
			}
			continue
		}
		if err != nil || cb.Status != tc.want {
			t.Fatalf("callback %+v error %v", cb, err)
		}
	}
}
