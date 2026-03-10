package payping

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
	defaultBaseURL = "https://api.payping.ir"
)

// Provider implements gopay.Provider for PayPing.
type Provider struct {
	apiKey  string
	baseURL string
	client  *http.Client
}

// Option configures PayPing provider behavior.
type Option func(*Provider)

// New creates a new PayPing provider.
//
// New never returns an error. Invalid configuration is reported at operation time.
func New(apiKey string, options ...Option) *Provider {
	p := &Provider{
		apiKey:  strings.TrimSpace(apiKey),
		baseURL: defaultBaseURL,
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
	return "payping"
}

// CreatePayment starts a new payment in PayPing.
func (p *Provider) CreatePayment(ctx context.Context, input gopay.CreatePaymentInput) (*gopay.CreatePaymentOutput, error) {
	if err := p.validateConfig(); err != nil {
		return nil, fmt.Errorf("create payment: %w", err)
	}
	if err := input.Validate(); err != nil {
		return nil, fmt.Errorf("create payment: %w", gopay.NewProviderError(p.Name(), "create_payment", "invalid_input", http.StatusBadRequest, err))
	}

	reqBody := map[string]any{
		"amount":      input.Amount,
		"returnUrl":   input.CallbackURL,
		"description": input.Description,
		"clientRefId": input.OrderID,
	}

	var upstream struct {
		Code any `json:"code"`
	}
	statusCode, raw, err := p.postJSON(ctx, "/v2/pay", reqBody, &upstream)
	if err != nil {
		return nil, fmt.Errorf("create payment: %w", err)
	}
	if statusCode >= http.StatusBadRequest {
		return nil, fmt.Errorf("create payment: %w", gopay.NewProviderError(p.Name(), "create_payment", "http_error", statusCode, gopay.ErrUpstreamUnavailable))
	}

	code := toString(upstream.Code)
	if code == "" {
		return nil, fmt.Errorf("create payment: %w", gopay.NewProviderError(p.Name(), "create_payment", "invalid_response", statusCode, gopay.ErrUpstreamUnavailable))
	}

	return &gopay.CreatePaymentOutput{
		PaymentID:   code,
		RedirectURL: "https://payping.ir/v2/pay/gotoipg/" + code,
		Raw:         raw,
	}, nil
}

// VerifyPayment verifies a payment in PayPing.
func (p *Provider) VerifyPayment(ctx context.Context, input gopay.VerifyPaymentInput) (*gopay.VerifyPaymentOutput, error) {
	if err := p.validateConfig(); err != nil {
		return nil, fmt.Errorf("verify payment: %w", err)
	}
	if err := input.Validate(); err != nil {
		return nil, fmt.Errorf("verify payment: %w", gopay.NewProviderError(p.Name(), "verify_payment", "invalid_input", http.StatusBadRequest, err))
	}

	reqBody := map[string]any{
		"refId":  input.ReferenceID,
		"amount": input.Amount,
	}

	var upstream struct {
		RefID  any   `json:"refid"`
		CardNo any   `json:"cardno"`
		Amount int64 `json:"amount"`
	}
	statusCode, raw, err := p.postJSON(ctx, "/v2/pay/verify", reqBody, &upstream)
	if err != nil {
		return nil, fmt.Errorf("verify payment: %w", err)
	}
	if statusCode >= http.StatusBadRequest {
		if statusCode == http.StatusUnprocessableEntity {
			return nil, fmt.Errorf("verify payment: %w", gopay.NewProviderError(p.Name(), "verify_payment", "verification_failed", statusCode, gopay.ErrVerificationFailed))
		}
		return nil, fmt.Errorf("verify payment: %w", gopay.NewProviderError(p.Name(), "verify_payment", "http_error", statusCode, gopay.ErrUpstreamUnavailable))
	}
	if toString(upstream.RefID) == "" {
		return nil, fmt.Errorf("verify payment: %w", gopay.NewProviderError(p.Name(), "verify_payment", "invalid_response", statusCode, gopay.ErrUpstreamUnavailable))
	}

	return &gopay.VerifyPaymentOutput{
		Succeeded:     true,
		TransactionID: toString(upstream.RefID),
		CardPan:       toString(upstream.CardNo),
		Fee:           0,
		Raw:           raw,
	}, nil
}

func (p *Provider) validateConfig() error {
	if p.apiKey == "" {
		return gopay.NewProviderError(p.Name(), "config", "missing_api_key", 0, gopay.ErrInvalidConfig)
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
	req.Header.Set("Authorization", "Bearer "+p.apiKey)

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
