package zarinpal

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/r6m/gopay/v2"
	"github.com/r6m/gopay/v2/internal/callback"
	"github.com/r6m/gopay/v2/internal/httpjson"
)

// NativeUnit is the amount unit used on this provider API.
const NativeUnit = gopay.UnitIRR

// AmountStepIRR is the exact amount increment accepted by the provider.
const AmountStepIRR int64 = 1

const defaultBaseURL = "https://api.zarinpal.com/pg/v4/payment"

// Provider implements gopay.Provider for Zarinpal.
type Provider struct {
	merchantID string
	baseURL    string
	client     *http.Client
}

// Option configures Zarinpal provider behavior.
type Option func(*Provider)

// New constructs a configured Zarinpal provider and validates its configuration.
func New(merchantID string, options ...Option) (*Provider, error) {
	p := &Provider{merchantID: strings.TrimSpace(merchantID), baseURL: defaultBaseURL, client: &http.Client{Timeout: 10 * time.Second}}
	for _, option := range options {
		if option != nil {
			option(p)
		}
	}
	if p.merchantID == "" {
		return nil, gopay.NewProviderError(p.Name(), "config", "missing_merchant_id", 0, gopay.ErrInvalidConfig)
	}
	if p.client == nil {
		return nil, gopay.NewProviderError(p.Name(), "config", "missing_http_client", 0, gopay.ErrInvalidConfig)
	}
	if err := httpjson.ValidateBaseURL(p.baseURL); err != nil {
		return nil, gopay.NewProviderError(p.Name(), "config", "invalid_base_url", 0, err)
	}
	return p, nil
}

// WithHTTPClient sets a custom HTTP client.
func WithHTTPClient(client *http.Client) Option { return func(p *Provider) { p.client = client } }

// WithBaseURL overrides the API base URL.
func WithBaseURL(baseURL string) Option {
	return func(p *Provider) { p.baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/") }
}

// Name returns the provider name.
func (p *Provider) Name() string { return "zarinpal" }

// NativeUnit describes the wire amount unit.
func (p *Provider) NativeUnit() gopay.Unit { return NativeUnit }

// AmountStepIRR describes the accepted public amount increment.
func (p *Provider) AmountStepIRR() int64 { return AmountStepIRR }

// CreatePayment starts a new payment in Zarinpal.
func (p *Provider) CreatePayment(ctx context.Context, input gopay.CreateInput) (*gopay.Payment, error) {
	if err := input.Validate(); err != nil {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "invalid_input", 0, err)
	}
	request := map[string]any{
		"merchant_id": p.merchantID, "amount": input.AmountIRR, "currency": "IRR",
		"callback_url": input.CallbackURL, "description": input.Description,
	}
	if len(input.Metadata) > 0 {
		request["metadata"] = input.Metadata
	}
	var response struct {
		Data struct {
			Authority string `json:"authority"`
			Code      int    `json:"code"`
		} `json:"data"`
		Errors json.RawMessage `json:"errors"`
	}
	status, _, err := httpjson.Post(ctx, p.client, p.baseURL+"/request.json", nil, request, &response)
	if err != nil {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "request_failed", status, err)
	}
	if status != http.StatusOK {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "http_error", status, httpjson.CreateStatusError(status))
	}
	if hasErrors(response.Errors) || response.Data.Code != 100 {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "provider_rejected", status, gopay.ErrProviderRejected)
	}
	if response.Data.Authority == "" {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "invalid_response", status, gopay.ErrUpstreamUnavailable)
	}
	return &gopay.Payment{Provider: p.Name(), OrderID: input.OrderID, AmountIRR: input.AmountIRR,
		PaymentID: response.Data.Authority, RedirectURL: "https://www.zarinpal.com/pg/StartPay/" + url.PathEscape(response.Data.Authority),
	}, nil
}

// VerifyPayment confirms a Zarinpal payment using its authority and original amount.
func (p *Provider) VerifyPayment(ctx context.Context, input gopay.Payment, cb gopay.Callback) (*gopay.Verification, error) {
	if err := gopay.ValidatePayment(p.Name(), input, cb); err != nil {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "invalid_input", 0, err)
	}
	if cb.PaymentID != input.PaymentID {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "callback_mismatch", 0, gopay.ErrInvalidRequest)
	}
	request := map[string]any{"merchant_id": p.merchantID, "authority": input.PaymentID, "amount": input.AmountIRR}
	var response struct {
		Data struct {
			RefID json.RawMessage `json:"ref_id"`
			Fee   int64           `json:"fee"`
			Card  json.RawMessage `json:"card_pan"`
			Code  int             `json:"code"`
		} `json:"data"`
		Errors json.RawMessage `json:"errors"`
	}
	status, _, err := httpjson.Post(ctx, p.client, p.baseURL+"/verify.json", nil, request, &response)
	if err != nil {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "request_failed", status, err)
	}
	if status != http.StatusOK {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "http_error", status, httpjson.VerifyStatusError(status))
	}
	if hasErrors(response.Errors) || (response.Data.Code != 100 && response.Data.Code != 101) {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "verification_failed", status, gopay.ErrVerificationFailed)
	}
	if response.Data.Fee < 0 {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "invalid_fee", status, gopay.ErrUpstreamUnavailable)
	}
	transactionID := httpjson.ScalarString(response.Data.RefID)
	if transactionID == "" {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "invalid_response", status, gopay.ErrUpstreamUnavailable)
	}
	return &gopay.Verification{
		TransactionID: transactionID, AlreadyVerified: response.Data.Code == 101,
		CardPan: httpjson.ScalarString(response.Data.Card), FeeIRR: response.Data.Fee,
	}, nil
}

var _ gopay.Provider = (*Provider)(nil)

func hasErrors(raw json.RawMessage) bool {
	s := strings.TrimSpace(string(raw))
	return s != "" && s != "null" && s != "[]" && s != "{}"
}

// ParseCallback parses Zarinpal's authority and status; success still requires verification.
func (p *Provider) ParseCallback(r *http.Request) (*gopay.Callback, error) {
	form, err := callback.Form(r)
	if err != nil {
		return nil, err
	}
	id, status := form.Get("Authority"), form.Get("Status")
	if strings.TrimSpace(id) == "" || (status != "OK" && status != "NOK") {
		return nil, gopay.ErrInvalidRequest
	}
	result := gopay.CallbackPending
	if status == "NOK" {
		result = gopay.CallbackCanceled
	}
	return &gopay.Callback{PaymentID: id, Status: result}, nil
}
