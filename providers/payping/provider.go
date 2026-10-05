package payping

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/r6m/gopay/v2"
	"github.com/r6m/gopay/v2/internal/callback"
	"github.com/r6m/gopay/v2/internal/httpjson"
)

// NativeUnit is the amount unit used on this provider API.
const NativeUnit = gopay.UnitToman

// AmountStepIRR is the exact amount increment accepted by the provider.
const AmountStepIRR int64 = 10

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

// NativeUnit describes the wire amount unit.
func (p *Provider) NativeUnit() gopay.Unit { return NativeUnit }

// AmountStepIRR describes the accepted public amount increment.
func (p *Provider) AmountStepIRR() int64 { return AmountStepIRR }

// CreatePayment starts a new payment in PayPing.
func (p *Provider) CreatePayment(ctx context.Context, input gopay.CreateInput) (*gopay.Payment, error) {
	if err := input.Validate(); err != nil {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "invalid_input", 0, err)
	}
	if strings.TrimSpace(input.OrderID) == "" || input.AmountIRR%AmountStepIRR != 0 || input.AmountIRR/AmountStepIRR > math.MaxInt32 {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "invalid_amount_or_order", 0, gopay.ErrInvalidRequest)
	}
	request := map[string]any{
		"amount":      input.AmountIRR / AmountStepIRR,
		"returnUrl":   input.CallbackURL,
		"description": input.Description,
		"clientRefId": input.OrderID,
	}
	var response struct {
		Code   string `json:"paymentCode"`
		URL    string `json:"url"`
		Amount int64  `json:"amount"`
	}
	status, _, err := httpjson.Post(ctx, p.client, p.baseURL+"/v3/pay", p.headers(), request, &response)
	if err != nil {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "request_failed", status, err)
	}
	if status != http.StatusOK {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "http_error", status, httpjson.CreateStatusError(status))
	}
	code := response.Code
	if code == "" || !httpjson.ValidRedirectURL(response.URL) || response.Amount != input.AmountIRR/AmountStepIRR {
		return nil, gopay.NewProviderError(p.Name(), "create_payment", "invalid_response", status, gopay.ErrUpstreamUnavailable)
	}
	return &gopay.Payment{Provider: p.Name(), OrderID: input.OrderID, AmountIRR: input.AmountIRR,
		PaymentID:   code,
		RedirectURL: response.URL,
	}, nil
}

// VerifyPayment confirms v3 paymentCode, paymentRefId, order and original amount.
func (p *Provider) VerifyPayment(ctx context.Context, input gopay.Payment, cb gopay.Callback) (*gopay.Verification, error) {
	if err := gopay.ValidatePayment(p.Name(), input, cb); err != nil {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "invalid_input", 0, err)
	}
	if (cb.OrderID != "" && cb.OrderID != input.OrderID) || (cb.PaymentID != "" && cb.PaymentID != input.PaymentID) || input.OrderID == "" || cb.Reference == "" || input.AmountIRR%AmountStepIRR != 0 || input.AmountIRR/AmountStepIRR > math.MaxInt32 {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "callback_mismatch", 0, gopay.ErrInvalidRequest)
	}
	refID, err := strconv.ParseInt(cb.Reference, 10, 64)
	if err != nil || refID <= 0 {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "invalid_reference", 0, gopay.ErrInvalidRequest)
	}
	request := map[string]any{"paymentCode": input.PaymentID, "paymentRefId": refID, "amount": input.AmountIRR / AmountStepIRR}
	var response verifyResponse
	status, raw, err := httpjson.Post(ctx, p.client, p.baseURL+"/v3/pay/verify", p.headers(), request, &response)
	if status == http.StatusAccepted || status == http.StatusBadGateway {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "processing", status, gopay.ErrUpstreamUnavailable)
	}
	if err != nil {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "request_failed", status, err)
	}
	already := false
	if status == http.StatusConflict {
		var conflict struct {
			MetaData struct {
				Code    int            `json:"code"`
				Message verifyResponse `json:"message"`
			} `json:"metaData"`
		}
		if json.Unmarshal(raw, &conflict) == nil && conflict.MetaData.Code == 110 {
			response = conflict.MetaData.Message
			already = true
		}
	}
	if status != http.StatusOK && !already {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "http_error", status, httpjson.VerifyStatusError(status))
	}
	if response.Code != input.PaymentID || response.ClientRefID != input.OrderID || response.Amount != input.AmountIRR/AmountStepIRR || response.RefID != refID {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "response_mismatch", status, gopay.ErrVerificationFailed)
	}
	if response.BusinessWage < 0 || response.BusinessWage > math.MaxInt64/AmountStepIRR {
		return nil, gopay.NewProviderError(p.Name(), "verify_payment", "invalid_fee", status, gopay.ErrUpstreamUnavailable)
	}
	return &gopay.Verification{TransactionID: strconv.FormatInt(response.RefID, 10), AlreadyVerified: already, CardPan: response.CardNumber, FeeIRR: response.BusinessWage * AmountStepIRR}, nil
}

type verifyResponse struct {
	Amount       int64  `json:"amount"`
	Code         string `json:"code"`
	ClientRefID  string `json:"clientRefId"`
	RefID        int64  `json:"paymentRefId"`
	CardNumber   string `json:"cardNumber"`
	BusinessWage int64  `json:"businessWage"`
}

// ParseCallback accepts the current v3 status/data form and the older direct v3
// form. Amounts in either callback are deliberately ignored.
func (p *Provider) ParseCallback(r *http.Request) (*gopay.Callback, error) {
	form, err := callback.Form(r)
	if err != nil {
		return nil, err
	}
	statusText := form.Get("status")
	if statusText == "" {
		statusText = form.Get("Status")
	}
	if statusText != "1" && statusText != "0" && statusText != "-1" {
		return nil, gopay.ErrInvalidRequest
	}
	result := &gopay.Callback{Status: gopay.CallbackPending}
	if statusText != "1" {
		result.Status = gopay.CallbackCanceled
	}
	if data := form.Get("data"); data != "" {
		var payload struct {
			PaymentCode string          `json:"paymentCode"`
			ClientRefID string          `json:"clientRefId"`
			RefID       json.RawMessage `json:"paymentRefId"`
		}
		if json.Unmarshal([]byte(data), &payload) != nil {
			return nil, gopay.ErrInvalidRequest
		}
		result.PaymentID, result.OrderID, result.Reference = payload.PaymentCode, payload.ClientRefID, httpjson.ScalarString(payload.RefID)
	} else {
		result.PaymentID, result.OrderID, result.Reference = form.Get("PaymentCode"), form.Get("ClientRefId"), form.Get("PaymentRefId")
	}
	if result.Status == gopay.CallbackPending {
		ref, err := strconv.ParseInt(result.Reference, 10, 64)
		if err != nil || ref <= 0 {
			return nil, gopay.ErrInvalidRequest
		}
	}
	return result, nil
}

func (p *Provider) headers() http.Header {
	h := make(http.Header)
	h.Set("Authorization", "Bearer "+p.apiKey)
	return h
}

var _ gopay.Provider = (*Provider)(nil)
