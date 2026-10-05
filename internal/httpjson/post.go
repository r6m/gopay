package httpjson

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/r6m/gopay/v2"
)

const maxResponseBytes = 1 << 20

// ValidateBaseURL checks the endpoint override before it is used in a request.
func ValidateBaseURL(baseURL string) error {
	u, err := url.Parse(baseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return fmt.Errorf("invalid base URL: %w", gopay.ErrInvalidConfig)
	}
	return nil
}

// ScalarString reads a gateway identifier represented as a JSON string or
// number without converting large integer IDs through float64.
func ScalarString(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var n json.Number
	if json.Unmarshal(raw, &n) == nil && !strings.ContainsAny(n.String(), ".eE") {
		return n.String()
	}
	return ""
}

// CreateStatusError classifies a non-successful payment creation response.
func CreateStatusError(status int) error {
	if status == http.StatusTooManyRequests || status >= http.StatusInternalServerError {
		return gopay.ErrUpstreamUnavailable
	}
	return gopay.ErrProviderRejected
}

// VerifyStatusError classifies a non-successful verification response.
func VerifyStatusError(status int) error {
	if status == http.StatusTooManyRequests || status >= http.StatusInternalServerError {
		return gopay.ErrUpstreamUnavailable
	}
	return gopay.ErrVerificationFailed
}

// Post sends a JSON request and decodes successful JSON responses. HTTP errors
// are returned to the caller with their status and body for gateway-specific
// classification. Transport and decoding errors retain their underlying cause.
func Post(ctx context.Context, client *http.Client, url string, headers http.Header, input, output any) (int, json.RawMessage, error) {
	payload, err := json.Marshal(input)
	if err != nil {
		return 0, nil, fmt.Errorf("encode request: %w: %w", gopay.ErrInvalidRequest, err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return 0, nil, fmt.Errorf("build request: %w: %w", gopay.ErrInvalidRequest, err)
	}
	req.Header = make(http.Header)
	for name, values := range headers {
		req.Header[name] = append([]string(nil), values...)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	// API redirects are never payment redirects. Do not forward merchant keys to
	// another endpoint, even when the caller supplies a client that follows redirects.
	safeClient := *client
	safeClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := safeClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return 0, nil, fmt.Errorf("send request: %w", ctx.Err())
		}
		return 0, nil, fmt.Errorf("send request: %w: %w", gopay.ErrUpstreamUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		if ctx.Err() != nil {
			return resp.StatusCode, nil, fmt.Errorf("read response: %w", ctx.Err())
		}
		return resp.StatusCode, nil, fmt.Errorf("read response: %w: %w", gopay.ErrUpstreamUnavailable, err)
	}
	if len(body) > maxResponseBytes {
		return resp.StatusCode, nil, fmt.Errorf("response exceeds %d bytes: %w", maxResponseBytes, gopay.ErrUpstreamUnavailable)
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return resp.StatusCode, body, nil
	}
	if err := json.Unmarshal(body, output); err != nil {
		return resp.StatusCode, body, fmt.Errorf("decode response: %w: %w", gopay.ErrUpstreamUnavailable, err)
	}
	return resp.StatusCode, body, nil
}

// ValidRedirectURL accepts absolute HTTPS redirect links without credentials.
func ValidRedirectURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && u.Fragment == ""
}
