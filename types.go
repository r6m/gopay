package gopay

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Provider creates and verifies payments for a gateway. Applications that need
// runtime selection can keep their configured providers in a local map.
type Provider interface {
	// CreatePayment starts a new payment request in the upstream gateway.
	CreatePayment(ctx context.Context, input CreatePaymentInput) (*CreatePaymentOutput, error)
	// VerifyPayment confirms a payment with the upstream gateway.
	VerifyPayment(ctx context.Context, input VerifyPaymentInput) (*VerifyPaymentOutput, error)
}

// CreatePaymentInput contains the shared fields used to create a payment.
type CreatePaymentInput struct {
	Amount      int64
	CallbackURL string
	Description string
	OrderID     string
	Metadata    map[string]string
}

// Validate validates CreatePaymentInput.
func (in CreatePaymentInput) Validate() error {
	if in.Amount <= 0 {
		return fmt.Errorf("amount must be greater than zero: %w", ErrInvalidRequest)
	}
	if strings.TrimSpace(in.CallbackURL) == "" {
		return fmt.Errorf("callback url is required: %w", ErrInvalidRequest)
	}
	return nil
}

// CreatePaymentOutput is the normalized output for payment creation.
type CreatePaymentOutput struct {
	PaymentID   string
	RedirectURL string
	Raw         json.RawMessage
}

// VerifyPaymentInput contains the identifiers and amount saved at creation,
// plus any reference supplied by the gateway callback. Each provider validates
// the fields it needs. Amount is in the same unit passed to CreatePayment.
type VerifyPaymentInput struct {
	PaymentID         string // ID returned by CreatePayment.
	OrderID           string // Merchant order ID supplied at creation.
	CallbackReference string // Reference supplied by the gateway callback, if any.
	Amount            int64  // Original payment amount; required by some gateways.
}

// VerifyPaymentOutput is returned only when the gateway confirms payment.
type VerifyPaymentOutput struct {
	TransactionID   string
	AlreadyVerified bool // The gateway reports that this payment was verified earlier.
	CardPan         string
	Fee             int64
	Raw             json.RawMessage
}

// ProviderError contains structured upstream/provider operation details.
type ProviderError struct {
	Provider   string
	Op         string
	Code       string
	HTTPStatus int
	Err        error
}

// Error implements error.
func (e *ProviderError) Error() string {
	if e == nil {
		return "<nil>"
	}
	parts := make([]string, 0, 4)
	if e.Provider != "" {
		parts = append(parts, "provider="+e.Provider)
	}
	if e.Op != "" {
		parts = append(parts, "op="+e.Op)
	}
	if e.Code != "" {
		parts = append(parts, "code="+e.Code)
	}
	if e.HTTPStatus != 0 {
		parts = append(parts, fmt.Sprintf("http_status=%d", e.HTTPStatus))
	}
	if len(parts) == 0 {
		if e.Err == nil {
			return "provider error"
		}
		return e.Err.Error()
	}
	if e.Err == nil {
		return strings.Join(parts, " ")
	}
	return strings.Join(parts, " ") + ": " + e.Err.Error()
}

// Unwrap returns the wrapped underlying error.
func (e *ProviderError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}
