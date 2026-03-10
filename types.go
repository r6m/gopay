package gopay

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Provider creates and verifies payments for a specific gateway.
type Provider interface {
	// Name returns the unique provider name used in the global registry.
	Name() string
	// CreatePayment starts a new payment request in the upstream gateway.
	CreatePayment(ctx context.Context, input CreatePaymentInput) (*CreatePaymentOutput, error)
	// VerifyPayment verifies a payment callback or reference in the upstream gateway.
	VerifyPayment(ctx context.Context, input VerifyPaymentInput) (*VerifyPaymentOutput, error)
}

// CreatePaymentInput is the normalized input for payment creation.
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
	Raw         map[string]string
}

// VerifyPaymentInput is the normalized input for payment verification.
type VerifyPaymentInput struct {
	PaymentID   string
	ReferenceID string
	Amount      int64
	Raw         map[string]string
}

// Validate validates VerifyPaymentInput.
func (in VerifyPaymentInput) Validate() error {
	if strings.TrimSpace(in.PaymentID) == "" && strings.TrimSpace(in.ReferenceID) == "" {
		return fmt.Errorf("payment_id or reference_id is required: %w", ErrInvalidRequest)
	}
	if in.Amount < 0 {
		return fmt.Errorf("amount cannot be negative: %w", ErrInvalidRequest)
	}
	return nil
}

// VerifyPaymentOutput is the normalized output for payment verification.
type VerifyPaymentOutput struct {
	Succeeded     bool
	TransactionID string
	CardPan       string
	Fee           int64
	Raw           map[string]string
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

// Is lets ProviderError match both itself and wrapped sentinels.
func (e *ProviderError) Is(target error) bool {
	if target == nil {
		return e == nil
	}
	return errors.Is(e.Err, target)
}
