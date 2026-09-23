package idpay

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/r6m/gopay"
	"github.com/r6m/gopay/internal/httpjson"
)

const defaultBaseURL = "https://api.idpay.ir/v1.1"

// Provider implements gopay.Provider for IDPay.
type Provider struct {
	apiKey    string
	baseURL   string
	client    *http.Client
	isSandbox bool
}

// Option configures IDPay provider behavior.
type Option func(*Provider)

// New constructs a configured IDPay provider and validates its configuration.
func New(apiKey string, options ...Option) (*Provider, error) {
	p := &Provider{apiKey: strings.TrimSpace(apiKey), baseURL: defaultBaseURL, client: &http.Client{Timeout: 10 * time.Second}}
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
func WithHTTPClient(client *http.Client) Option { return func(p *Provider) { p.client = client } }

// WithBaseURL overrides the API base URL.
func WithBaseURL(baseURL string) Option {
	return func(p *Provider) { p.baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/") }
}

// WithSandbox enables or disables sandbox mode.
func WithSandbox(enabled bool) Option { return func(p *Provider) { p.isSandbox = enabled } }

// Name returns the provider name.
func (p *Provider) Name() string { return "idpay" }

// CreatePayment starts a new payment in IDPay.
func (p *Provider) CreatePayment(ctx context.Context, input gopay.CreatePaymentInput) (*gopay.CreatePaymentOutput, error) {
	if err := input.Validate(); err != nil {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "invalid_input", 0, err)
	}
	if strings.TrimSpace(input.OrderID) == "" {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "missing_order_id", 0, gopay.ErrInvalidRequest)
	}
	request := map[string]any{"order_id": input.OrderID, "amount": input.Amount, "callback": input.CallbackURL, "description": input.Description}
	if len(input.Metadata) > 0 {
		request["metadata"] = input.Metadata
	}
	var response struct {
		ID   string `json:"id"`
		Link string `json:"link"`
	}
	status, raw, err := httpjson.Post(ctx, p.client, p.baseURL+"/payment", p.headers(), request, &response)
	if err != nil {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "request_failed", status, err)
	}
	if status >= http.StatusBadRequest {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "http_error", status, httpjson.CreateStatusError(status))
	}
	if response.ID == "" || response.Link == "" {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "invalid_response", status, gopay.ErrUpstreamUnavailable)
	}
	return &gopay.CreatePaymentOutput{PaymentID: response.ID, RedirectURL: response.Link, Raw: raw}, nil
}

// VerifyPayment confirms an IDPay payment using its payment ID and merchant order ID.
func (p *Provider) VerifyPayment(ctx context.Context, input gopay.VerifyPaymentInput) (*gopay.VerifyPaymentOutput, error) {
	if strings.TrimSpace(input.PaymentID) == "" || strings.TrimSpace(input.OrderID) == "" {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "missing_payment_or_order_id", 0, gopay.ErrInvalidRequest)
	}
	if input.Amount < 0 {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "invalid_amount", 0, gopay.ErrInvalidRequest)
	}
	request := map[string]any{"id": input.PaymentID, "order_id": input.OrderID}
	var response struct {
		Status  int             `json:"status"`
		TrackID json.RawMessage `json:"track_id"`
		Payment struct {
			CardNo string `json:"card_no"`
			Fee    int64  `json:"fee"`
		} `json:"payment"`
	}
	status, raw, err := httpjson.Post(ctx, p.client, p.baseURL+"/payment/verify", p.headers(), request, &response)
	if err != nil {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "request_failed", status, err)
	}
	if status >= http.StatusBadRequest {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "http_error", status, httpjson.VerifyStatusError(status))
	}
	if response.Status != 100 && response.Status != 101 {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "verification_failed", status, gopay.ErrVerificationFailed)
	}
	transactionID := httpjson.ScalarString(response.TrackID)
	if transactionID == "" {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "invalid_response", status, gopay.ErrUpstreamUnavailable)
	}
	return &gopay.VerifyPaymentOutput{TransactionID: transactionID, AlreadyVerified: response.Status == 101, CardPan: response.Payment.CardNo, Fee: response.Payment.Fee, Raw: raw}, nil
}

func (p *Provider) headers() http.Header {
	h := make(http.Header)
	h.Set("X-API-KEY", p.apiKey)
	if p.isSandbox {
		h.Set("X-SANDBOX", "1")
	}
	return h
}

var _ gopay.Provider = (*Provider)(nil)
