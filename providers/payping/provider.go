package payping

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/r6m/gopay"
	"github.com/r6m/gopay/internal/httpjson"
)

const defaultBaseURL = "https://api.payping.ir"

// Provider implements gopay.Provider for PayPing.
type Provider struct {
	apiKey  string
	baseURL string
	client  *http.Client
}

// Option configures PayPing provider behavior.
type Option func(*Provider)

// New constructs a configured PayPing provider and validates its configuration.
func New(apiKey string, options ...Option) (*Provider, error) {
	p := &Provider{
		apiKey:  strings.TrimSpace(apiKey),
		baseURL: defaultBaseURL,
		client:  &http.Client{Timeout: 10 * time.Second},
	}
	for _, option := range options {
		if option != nil {
			option(p)
		}
	}
	if p.apiKey == "" {
		return nil, gopay.NewProviderError(p.Name(), "config", "missing_api_key", 0, gopay.ErrInvalidConfig)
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
func WithHTTPClient(client *http.Client) Option {
	return func(p *Provider) { p.client = client }
}

// WithBaseURL overrides the API base URL.
func WithBaseURL(baseURL string) Option {
	return func(p *Provider) { p.baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/") }
}

// Name returns the provider name.
func (p *Provider) Name() string { return "payping" }

// CreatePayment starts a new payment in PayPing.
func (p *Provider) CreatePayment(ctx context.Context, input gopay.CreatePaymentInput) (*gopay.CreatePaymentOutput, error) {
	if err := input.Validate(); err != nil {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "invalid_input", 0, err)
	}
	request := map[string]any{
		"amount":      input.Amount,
		"returnUrl":   input.CallbackURL,
		"description": input.Description,
		"clientRefId": input.OrderID,
	}
	var response struct {
		Code json.RawMessage `json:"code"`
	}
	status, raw, err := httpjson.Post(ctx, p.client, p.baseURL+"/v2/pay", p.headers(), request, &response)
	if err != nil {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "request_failed", status, err)
	}
	if status >= http.StatusBadRequest {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "http_error", status, httpjson.CreateStatusError(status))
	}
	code := httpjson.ScalarString(response.Code)
	if code == "" {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "invalid_response", status, gopay.ErrUpstreamUnavailable)
	}
	return &gopay.CreatePaymentOutput{
		PaymentID:   code,
		RedirectURL: "https://payping.ir/v2/pay/gotoipg/" + code,
		Raw:         raw,
	}, nil
}

// VerifyPayment confirms a PayPing payment using the callback's refid and the original amount.
func (p *Provider) VerifyPayment(ctx context.Context, input gopay.VerifyPaymentInput) (*gopay.VerifyPaymentOutput, error) {
	if strings.TrimSpace(input.CallbackReference) == "" || input.Amount <= 0 {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "missing_reference_or_amount", 0, gopay.ErrInvalidRequest)
	}
	request := map[string]any{"refId": input.CallbackReference, "amount": input.Amount}
	var response struct {
		RefID  json.RawMessage `json:"refid"`
		CardNo json.RawMessage `json:"cardno"`
	}
	status, raw, err := httpjson.Post(ctx, p.client, p.baseURL+"/v2/pay/verify", p.headers(), request, &response)
	if err != nil {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "request_failed", status, err)
	}
	if status >= http.StatusBadRequest {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "http_error", status, httpjson.VerifyStatusError(status))
	}
	transactionID := httpjson.ScalarString(response.RefID)
	if transactionID == "" {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "invalid_response", status, gopay.ErrUpstreamUnavailable)
	}
	return &gopay.VerifyPaymentOutput{
		TransactionID: transactionID,
		CardPan:       httpjson.ScalarString(response.CardNo),
		Raw:           raw,
	}, nil
}

func (p *Provider) headers() http.Header {
	h := make(http.Header)
	h.Set("Authorization", "Bearer "+p.apiKey)
	return h
}

var _ gopay.Provider = (*Provider)(nil)
