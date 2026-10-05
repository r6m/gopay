package idpay

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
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

// NativeUnit describes the wire amount unit.
func (p *Provider) NativeUnit() gopay.Unit { return NativeUnit }

// AmountStepIRR describes the accepted public amount increment.
func (p *Provider) AmountStepIRR() int64 { return AmountStepIRR }

// CreatePayment starts a new payment in IDPay.
func (p *Provider) CreatePayment(ctx context.Context, input gopay.CreateInput) (*gopay.Payment, error) {
	if err := input.Validate(); err != nil {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "invalid_input", 0, err)
	}
	if strings.TrimSpace(input.OrderID) == "" {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "missing_order_id", 0, gopay.ErrInvalidRequest)
	}
	request := map[string]any{"order_id": input.OrderID, "amount": input.AmountIRR, "callback": input.CallbackURL, "desc": input.Description}
	if len(input.Metadata) > 0 {
		request["metadata"] = input.Metadata
	}
	var response struct {
		ID   string `json:"id"`
		Link string `json:"link"`
	}
	status, _, err := httpjson.Post(ctx, p.client, p.baseURL+"/payment", p.headers(), request, &response)
	if err != nil {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "request_failed", status, err)
	}
	if status != http.StatusOK && status != http.StatusCreated {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "http_error", status, httpjson.CreateStatusError(status))
	}
	if response.ID == "" || !httpjson.ValidRedirectURL(response.Link) {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "invalid_response", status, gopay.ErrUpstreamUnavailable)
	}
	return &gopay.Payment{Provider: p.Name(), OrderID: input.OrderID, AmountIRR: input.AmountIRR, PaymentID: response.ID, RedirectURL: response.Link}, nil
}

// VerifyPayment confirms an IDPay payment using its payment ID and merchant order ID.
func (p *Provider) VerifyPayment(ctx context.Context, input gopay.Payment, cb gopay.Callback) (*gopay.Verification, error) {
	if err := gopay.ValidatePayment(p.Name(), input, cb); err != nil {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "invalid_input", 0, err)
	}
	if cb.PaymentID != input.PaymentID || cb.OrderID != input.OrderID || input.OrderID == "" {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "callback_mismatch", 0, gopay.ErrInvalidRequest)
	}
	request := map[string]any{"id": input.PaymentID, "order_id": input.OrderID}
	var response struct {
		Status  int             `json:"status"`
		ID      string          `json:"id"`
		OrderID string          `json:"order_id"`
		Amount  json.RawMessage `json:"amount"`
		TrackID json.RawMessage `json:"track_id"`
		Payment struct {
			CardNo string `json:"card_no"`
			Fee    int64  `json:"fee"`
		} `json:"payment"`
	}
	status, _, err := httpjson.Post(ctx, p.client, p.baseURL+"/payment/verify", p.headers(), request, &response)
	if err != nil {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "request_failed", status, err)
	}
	if status != http.StatusOK {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "http_error", status, httpjson.VerifyStatusError(status))
	}
	if response.Status != 100 && response.Status != 101 {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "verification_failed", status, gopay.ErrVerificationFailed)
	}
	if response.ID != input.PaymentID || response.OrderID != input.OrderID || httpjson.ScalarString(response.Amount) != strconv.FormatInt(input.AmountIRR, 10) {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "response_mismatch", status, gopay.ErrVerificationFailed)
	}
	if response.Payment.Fee < 0 {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "invalid_fee", status, gopay.ErrUpstreamUnavailable)
	}
	transactionID := httpjson.ScalarString(response.TrackID)
	if transactionID == "" {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "invalid_response", status, gopay.ErrUpstreamUnavailable)
	}
	return &gopay.Verification{TransactionID: transactionID, AlreadyVerified: response.Status == 101, CardPan: response.Payment.CardNo, FeeIRR: response.Payment.Fee}, nil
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

// ParseCallback parses IDPay's identifiers and status without accepting callback amounts.
func (p *Provider) ParseCallback(r *http.Request) (*gopay.Callback, error) {
	form, err := callback.Form(r)
	if err != nil {
		return nil, err
	}
	id, order := form.Get("id"), form.Get("order_id")
	status, err := strconv.Atoi(form.Get("status"))
	if err != nil || strings.TrimSpace(id) == "" || strings.TrimSpace(order) == "" || status <= 0 {
		return nil, gopay.ErrInvalidRequest
	}
	var result gopay.CallbackStatus
	switch status {
	case 1, 2, 3, 4, 5, 6:
		result = gopay.CallbackCanceled
	case 10, 100, 101, 200:
		result = gopay.CallbackPending
	default:
		return nil, gopay.ErrInvalidRequest
	}
	return &gopay.Callback{PaymentID: id, OrderID: order, Status: result}, nil
}
