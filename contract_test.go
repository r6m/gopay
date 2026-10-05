package gopay_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/r6m/gopay/v2"
	"github.com/r6m/gopay/v2/providers/idpay"
	"github.com/r6m/gopay/v2/providers/payping"
	"github.com/r6m/gopay/v2/providers/zarinpal"
)

// All adapters exercise the same application flow, including persistence, with
// no provider-specific verification inputs reconstructed by the application.
func TestProviderContract(t *testing.T) {
	cases := []struct {
		name                                           string
		unit                                           gopay.Unit
		step                                           int64
		new                                            func(string) (gopay.Provider, error)
		createPath, verifyPath, createJSON, verifyJSON string
		callback                                       url.Values
	}{
		{"zarinpal", gopay.UnitIRR, 1, func(base string) (gopay.Provider, error) { return zarinpal.New("merchant", zarinpal.WithBaseURL(base)) }, "/request.json", "/verify.json", `{"data":{"code":100,"authority":"authority-1"},"errors":[]}`, `{"data":{"code":100,"ref_id":1234567890123456789,"fee":20},"errors":[]}`, url.Values{"Authority": {"authority-1"}, "Status": {"OK"}}},
		{"idpay", gopay.UnitIRR, 1, func(base string) (gopay.Provider, error) { return idpay.New("key", idpay.WithBaseURL(base)) }, "/payment", "/payment/verify", `{"id":"payment-1","link":"https://idpay.ir/p/1"}`, `{"id":"payment-1","order_id":"order-1","amount":"150000","status":100,"track_id":1234567890123456789}`, url.Values{"id": {"payment-1"}, "order_id": {"order-1"}, "status": {"10"}, "amount": {"1"}}},
		{"payping", gopay.UnitToman, 10, func(base string) (gopay.Provider, error) { return payping.New("key", payping.WithBaseURL(base)) }, "/v3/pay", "/v3/pay/verify", `{"paymentCode":"payment-1","url":"https://payping.ir/pay/1","amount":15000}`, `{"code":"payment-1","clientRefId":"order-1","amount":15000,"paymentRefId":1234567890123456789,"businessWage":2}`, url.Values{"status": {"1"}, "data": {`{"paymentCode":"payment-1","clientRefId":"order-1","paymentRefId":1234567890123456789,"amount":1}`}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]json.RawMessage
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				switch r.URL.Path {
				case tc.createPath:
					want := int64(150000)
					if tc.unit == gopay.UnitToman {
						want /= 10
					}
					if string(body["amount"]) != fmt.Sprint(want) {
						t.Errorf("wire amount %s want %d", body["amount"], want)
					}
					if tc.name == "idpay" {
						w.WriteHeader(http.StatusCreated)
					}
					_, _ = w.Write([]byte(tc.createJSON))
				case tc.verifyPath:
					if tc.name == "payping" && string(body["paymentCode"]) != `"payment-1"` {
						t.Errorf("verification omitted saved payment code: %s", body["paymentCode"])
					}
					_, _ = w.Write([]byte(tc.verifyJSON))
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			provider, err := tc.new(srv.URL)
			if err != nil {
				t.Fatal(err)
			}
			if provider.NativeUnit() != tc.unit || provider.AmountStepIRR() != tc.step {
				t.Fatal("wrong provider metadata")
			}
			created, err := provider.CreatePayment(context.Background(), gopay.CreateInput{AmountIRR: 150000, OrderID: "order-1", CallbackURL: "https://example.com/callback"})
			if err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(created)
			if err != nil {
				t.Fatal(err)
			}
			var saved gopay.Payment
			if err = json.Unmarshal(data, &saved); err != nil {
				t.Fatal(err)
			}
			if saved.Provider != tc.name || saved.AmountIRR != 150000 || saved.OrderID != "order-1" {
				t.Fatalf("incomplete persisted payment %+v", saved)
			}
			r := httptest.NewRequest(http.MethodPost, "https://example.com/callback", strings.NewReader(tc.callback.Encode()))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			cb, err := provider.ParseCallback(r)
			if err != nil {
				t.Fatal(err)
			}
			verified, err := provider.VerifyPayment(context.Background(), saved, *cb)
			if err != nil {
				t.Fatal(err)
			}
			if verified.TransactionID != "1234567890123456789" || verified.AlreadyVerified {
				t.Fatalf("wrong verification %+v", verified)
			}
			if tc.name != "idpay" && verified.FeeIRR != 20 {
				t.Fatalf("wrong IRR fee %+v", verified)
			}
			wrong := saved
			wrong.Provider = "another-provider"
			if _, err = provider.VerifyPayment(context.Background(), wrong, *cb); !errors.Is(err, gopay.ErrInvalidRequest) {
				t.Fatalf("wrong provider accepted: %v", err)
			}
			cb.Status = gopay.CallbackCanceled
			if _, err = provider.VerifyPayment(context.Background(), saved, *cb); !errors.Is(err, gopay.ErrInvalidRequest) {
				t.Fatalf("canceled callback accepted: %v", err)
			}
		})
	}
}

func TestCallbacksRejectAmbiguousAndOversizeForms(t *testing.T) {
	p, _ := zarinpal.New("merchant")
	for _, query := range []string{"Authority=a&Authority=b&Status=OK", "Authority=a&Status=OK&Status=NOK", strings.Repeat("x", 20<<10)} {
		r := httptest.NewRequest(http.MethodGet, "https://example.com/callback?"+query, nil)
		if _, err := p.ParseCallback(r); !errors.Is(err, gopay.ErrInvalidRequest) {
			t.Fatalf("accepted invalid query: %v", err)
		}
	}
	r := httptest.NewRequest(http.MethodPost, "https://example.com/callback?Authority=a", strings.NewReader("Authority=b&Status=OK"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if _, err := p.ParseCallback(r); !errors.Is(err, gopay.ErrInvalidRequest) {
		t.Fatalf("accepted conflicting body: %v", err)
	}
	r = httptest.NewRequest(http.MethodPost, "https://example.com/callback", strings.NewReader("Authority="+strings.Repeat("x", 20<<10)))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if _, err := p.ParseCallback(r); !errors.Is(err, gopay.ErrInvalidRequest) {
		t.Fatalf("accepted oversized body: %v", err)
	}
}
