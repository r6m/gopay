// Package gopay normalizes Iranian payment gateways. All public amounts are IRR.
package gopay

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// Unit describes a provider's wire amount unit; public amounts always use IRR.
type Unit string

const (
	UnitIRR   Unit = "IRR"
	UnitToman Unit = "IRT"
)

// Provider owns payment protocol details. Applications own configuration storage,
// gateway selection, intent authentication and exactly-once settlement.
type Provider interface {
	NativeUnit() Unit
	AmountStepIRR() int64
	CreatePayment(context.Context, CreateInput) (*Payment, error)
	ParseCallback(*http.Request) (*Callback, error)
	VerifyPayment(context.Context, Payment, Callback) (*Verification, error)
}

// CreateInput contains shared payment fields. AmountIRR is always Iranian rials.
type CreateInput struct {
	AmountIRR   int64
	CallbackURL string
	Description string
	OrderID     string
	Metadata    map[string]string
}

func (in CreateInput) Validate() error {
	if in.AmountIRR <= 0 {
		return fmt.Errorf("amount must be positive: %w", ErrInvalidRequest)
	}
	u, err := url.Parse(in.CallbackURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.Fragment != "" {
		return fmt.Errorf("absolute HTTP callback URL required: %w", ErrInvalidRequest)
	}
	return nil
}

// Payment is the immutable creation record. Persist it server-side along with the
// gateway configuration version, and supply that same record to verification.
type Payment struct {
	Provider    string `json:"provider"`
	PaymentID   string `json:"paymentId"`
	OrderID     string `json:"orderId"`
	AmountIRR   int64  `json:"amountIRR"`
	RedirectURL string `json:"redirectURL"`
}

type CallbackStatus string

const (
	// CallbackPending is a callback reporting success, awaiting network verification.
	CallbackPending  CallbackStatus = "pending"
	CallbackCanceled CallbackStatus = "canceled"
)

// Callback is untrusted parsed data. Only VerifyPayment can confirm payment.
type Callback struct {
	PaymentID string         `json:"paymentId"`
	OrderID   string         `json:"orderId"`
	Reference string         `json:"reference"`
	Status    CallbackStatus `json:"status"`
}

// Verification is returned only after upstream confirmation. Repeat verification
// does not authorize another credit: applications enforce settlement uniqueness.
type Verification struct {
	TransactionID   string `json:"transactionId"`
	AlreadyVerified bool   `json:"alreadyVerified"`
	CardPan         string `json:"cardPan,omitempty"`
	FeeIRR          int64  `json:"feeIRR"`
}

// ValidatePayment rejects wrong provider records and malformed callback states.
// Provider adapters additionally enforce their protocol's correlation fields.
func ValidatePayment(provider string, payment Payment, callback Callback) error {
	if payment.Provider != provider || strings.TrimSpace(payment.PaymentID) == "" || payment.AmountIRR <= 0 {
		return fmt.Errorf("invalid saved payment: %w", ErrInvalidRequest)
	}
	if callback.Status != CallbackPending {
		return fmt.Errorf("callback is not awaiting verification: %w", ErrInvalidRequest)
	}
	return nil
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
