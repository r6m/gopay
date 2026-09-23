package zarinpal

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/r6m/gopay"
	"github.com/r6m/gopay/internal/httpjson"
)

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

// CreatePayment starts a new payment in Zarinpal.
func (p *Provider) CreatePayment(ctx context.Context, input gopay.CreatePaymentInput) (*gopay.CreatePaymentOutput, error) {
	if err := input.Validate(); err != nil {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "invalid_input", 0, err)
	}
	request := map[string]any{
		"merchant_id": p.merchantID, "amount": input.Amount,
		"callback_url": input.CallbackURL, "description": input.Description,
	}
	if len(input.Metadata) > 0 {
		request["metadata"] = input.Metadata
	}
	var response struct {
		Data struct {
			Authority string `json:"authority"`
		} `json:"data"`
		Errors map[string]any `json:"errors"`
	}
	status, raw, err := httpjson.Post(ctx, p.client, p.baseURL+"/request.json", nil, request, &response)
	if err != nil {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "request_failed", status, err)
	}
	if status >= http.StatusBadRequest {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "http_error", status, httpjson.CreateStatusError(status))
	}
	if len(response.Errors) > 0 {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "provider_rejected", status, gopay.ErrProviderRejected)
	}
	if response.Data.Authority == "" {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "invalid_response", status, gopay.ErrUpstreamUnavailable)
	}
	return &gopay.CreatePaymentOutput{
		PaymentID: response.Data.Authority, RedirectURL: "https://www.zarinpal.com/pg/StartPay/" + response.Data.Authority, Raw: raw,
	}, nil
}

// VerifyPayment confirms a Zarinpal payment using its authority and original amount.
func (p *Provider) VerifyPayment(ctx context.Context, input gopay.VerifyPaymentInput) (*gopay.VerifyPaymentOutput, error) {
	if strings.TrimSpace(input.PaymentID) == "" || input.Amount <= 0 {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "missing_payment_id_or_amount", 0, gopay.ErrInvalidRequest)
	}
	request := map[string]any{"merchant_id": p.merchantID, "authority": input.PaymentID, "amount": input.Amount}
	var response struct {
		Data struct {
			RefID json.RawMessage `json:"ref_id"`
			Fee   int64           `json:"fee"`
			Card  json.RawMessage `json:"card_pan"`
			Code  int             `json:"code"`
		} `json:"data"`
		Errors map[string]any `json:"errors"`
	}
	status, raw, err := httpjson.Post(ctx, p.client, p.baseURL+"/verify.json", nil, request, &response)
	if err != nil {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "request_failed", status, err)
	}
	if status >= http.StatusBadRequest {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "http_error", status, httpjson.VerifyStatusError(status))
	}
	if len(response.Errors) > 0 || (response.Data.Code != 100 && response.Data.Code != 101) {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "verification_failed", status, gopay.ErrVerificationFailed)
	}
	transactionID := httpjson.ScalarString(response.Data.RefID)
	if transactionID == "" {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "invalid_response", status, gopay.ErrUpstreamUnavailable)
	}
	return &gopay.VerifyPaymentOutput{
		TransactionID: transactionID, AlreadyVerified: response.Data.Code == 101,
		CardPan: httpjson.ScalarString(response.Data.Card), Fee: response.Data.Fee, Raw: raw,
	}, nil
}

var _ gopay.Provider = (*Provider)(nil)
