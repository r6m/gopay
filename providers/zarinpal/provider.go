package zarinpal

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/r6m/gopay"
)

const (
	defaultBaseURL = "https://api.zarinpal.com/pg/v4/payment"
)

// Provider implements gopay.Provider for Zarinpal.
type Provider struct {
	merchantID string
	baseURL    string
	client     *http.Client
}

// Option configures Zarinpal provider behavior.
type Option func(*Provider)

// New creates a new Zarinpal provider.
//
// New never returns an error. Invalid configuration is reported at operation time.
func New(merchantID string, options ...Option) *Provider {
	p := &Provider{
		merchantID: strings.TrimSpace(merchantID),
		baseURL:    defaultBaseURL,
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
	for _, option := range options {
		if option != nil {
			option(p)
		}
	}
	return p
}

// WithHTTPClient sets a custom HTTP client.
func WithHTTPClient(client *http.Client) Option {
	return func(p *Provider) {
		if client != nil {
			p.client = client
		}
	}
}

// WithBaseURL overrides the API base URL.
func WithBaseURL(baseURL string) Option {
	return func(p *Provider) {
		if trimmed := strings.TrimSpace(baseURL); trimmed != "" {
			p.baseURL = strings.TrimRight(trimmed, "/")
		}
	}
}

// Name returns the provider name.
func (p *Provider) Name() string {
	return "zarinpal"
}

// CreatePayment starts a new payment in Zarinpal.
func (p *Provider) CreatePayment(ctx context.Context, input gopay.CreatePaymentInput) (*gopay.CreatePaymentOutput, error) {
	if err := p.validateConfig(); err != nil {
		return nil, fmt.Errorf("create payment: %w", err)
	}
	if err := input.Validate(); err != nil {
		return nil, fmt.Errorf("create payment: %w", gopay.NewProviderError(p.Name(), "create_payment", "invalid_input", http.StatusBadRequest, err))
	}

	reqBody := map[string]any{
		"merchant_id":  p.merchantID,
		"amount":       input.Amount,
		"callback_url": input.CallbackURL,
		"description":  input.Description,
		"metadata":     input.Metadata,
	}

	var upstream struct {
		Data struct {
			Authority string `json:"authority"`
			Fee       int64  `json:"fee"`
		} `json:"data"`
		Errors map[string]any `json:"errors"`
	}
	statusCode, raw, err := p.postJSON(ctx, "/request.json", reqBody, &upstream)
	if err != nil {
		return nil, fmt.Errorf("create payment: %w", err)
	}
	if statusCode >= http.StatusBadRequest {
		return nil, fmt.Errorf("create payment: %w", gopay.NewProviderError(p.Name(), "create_payment", "http_error", statusCode, gopay.ErrUpstreamUnavailable))
	}
	if len(upstream.Errors) > 0 || upstream.Data.Authority == "" {
		return nil, fmt.Errorf("create payment: %w", gopay.NewProviderError(p.Name(), "create_payment", "invalid_response", statusCode, gopay.ErrUpstreamUnavailable))
	}

	return &gopay.CreatePaymentOutput{
		PaymentID:   upstream.Data.Authority,
		RedirectURL: "https://www.zarinpal.com/pg/StartPay/" + upstream.Data.Authority,
		Raw:         raw,
	}, nil
}

// VerifyPayment verifies a payment in Zarinpal.
func (p *Provider) VerifyPayment(ctx context.Context, input gopay.VerifyPaymentInput) (*gopay.VerifyPaymentOutput, error) {
	if err := p.validateConfig(); err != nil {
		return nil, fmt.Errorf("verify payment: %w", err)
	}
	if err := input.Validate(); err != nil {
		return nil, fmt.Errorf("verify payment: %w", gopay.NewProviderError(p.Name(), "verify_payment", "invalid_input", http.StatusBadRequest, err))
	}

	reqBody := map[string]any{
		"merchant_id": p.merchantID,
		"authority":   input.PaymentID,
		"amount":      input.Amount,
	}
	var upstream struct {
		Data struct {
			RefID any   `json:"ref_id"`
			Fee   int64 `json:"fee"`
			Card  any   `json:"card_pan"`
			Code  int   `json:"code"`
		} `json:"data"`
		Errors map[string]any `json:"errors"`
	}

	statusCode, raw, err := p.postJSON(ctx, "/verify.json", reqBody, &upstream)
	if err != nil {
		return nil, fmt.Errorf("verify payment: %w", err)
	}
	if statusCode >= http.StatusBadRequest {
		return nil, fmt.Errorf("verify payment: %w", gopay.NewProviderError(p.Name(), "verify_payment", "http_error", statusCode, gopay.ErrUpstreamUnavailable))
	}
	if len(upstream.Errors) > 0 {
		return nil, fmt.Errorf("verify payment: %w", gopay.NewProviderError(p.Name(), "verify_payment", "verification_failed", statusCode, gopay.ErrVerificationFailed))
	}

	if upstream.Data.Code != 100 && upstream.Data.Code != 101 {
		return nil, fmt.Errorf("verify payment: %w", gopay.NewProviderError(p.Name(), "verify_payment", "verification_failed", statusCode, gopay.ErrVerificationFailed))
	}

	return &gopay.VerifyPaymentOutput{
		Succeeded:     true,
		TransactionID: toString(upstream.Data.RefID),
		CardPan:       toString(upstream.Data.Card),
		Fee:           upstream.Data.Fee,
		Raw:           raw,
	}, nil
}

func (p *Provider) validateConfig() error {
	if p.merchantID == "" {
		return gopay.NewProviderError(p.Name(), "config", "missing_merchant_id", 0, gopay.ErrInvalidConfig)
	}
	if p.client == nil {
		return gopay.NewProviderError(p.Name(), "config", "missing_http_client", 0, gopay.ErrInvalidConfig)
	}
	return nil
}

func (p *Provider) postJSON(ctx context.Context, path string, body any, dest any) (int, map[string]string, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return 0, nil, gopay.NewProviderError(p.Name(), "marshal", "marshal_failed", 0, gopay.ErrInvalidRequest)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+path, bytes.NewReader(payload))
	if err != nil {
		return 0, nil, gopay.NewProviderError(p.Name(), "build_request", "request_build_failed", 0, gopay.ErrInvalidRequest)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return 0, nil, gopay.NewProviderError(p.Name(), "http_do", "upstream_unavailable", 0, gopay.ErrUpstreamUnavailable)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, nil, gopay.NewProviderError(p.Name(), "read_body", "read_failed", resp.StatusCode, gopay.ErrUpstreamUnavailable)
	}

	raw := make(map[string]string)
	if len(bodyBytes) > 0 {
		var rawAny map[string]any
		if err := json.Unmarshal(bodyBytes, &rawAny); err == nil {
			raw = stringifyMap(rawAny)
		}
		if dest != nil {
			if err := json.Unmarshal(bodyBytes, dest); err != nil {
				return resp.StatusCode, raw, gopay.NewProviderError(p.Name(), "decode_response", "decode_failed", resp.StatusCode, gopay.ErrUpstreamUnavailable)
			}
		}
	}

	return resp.StatusCode, raw, nil
}

func stringifyMap(raw map[string]any) map[string]string {
	if len(raw) == 0 {
		return nil
	}
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		out[k] = toString(v)
	}
	return out
}

func toString(v any) string {
	switch value := v.(type) {
	case string:
		return value
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	case int:
		return strconv.Itoa(value)
	case int64:
		return strconv.FormatInt(value, 10)
	case bool:
		if value {
			return "true"
		}
		return "false"
	default:
		return fmt.Sprintf("%v", v)
	}
}
