package gopay_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/r6m/gopay"
)

func TestProviderErrorIsAndAs(t *testing.T) {
	err := fmt.Errorf("wrapped: %w", gopay.NewProviderError("idpay", "verify_payment", "failed", 422, gopay.ErrVerificationFailed))
	if !errors.Is(err, gopay.ErrVerificationFailed) {
		t.Fatalf("expected ErrVerificationFailed, got %v", err)
	}
	var providerErr *gopay.ProviderError
	if !errors.As(err, &providerErr) {
		t.Fatalf("expected ProviderError, got %v", err)
	}
	if providerErr.Provider != "idpay" || providerErr.Op != "verify_payment" || providerErr.HTTPStatus != 422 {
		t.Fatalf("unexpected provider error: %+v", providerErr)
	}
	if !strings.Contains(providerErr.Error(), "provider=idpay") {
		t.Fatalf("error does not include provider metadata: %s", providerErr.Error())
	}
}

func TestCreatePaymentInputValidate(t *testing.T) {
	tests := []struct {
		name  string
		input gopay.CreatePaymentInput
		valid bool
	}{
		{"valid", gopay.CreatePaymentInput{Amount: 1000, CallbackURL: "https://example.com/callback"}, true},
		{"zero amount", gopay.CreatePaymentInput{CallbackURL: "https://example.com/callback"}, false},
		{"missing callback", gopay.CreatePaymentInput{Amount: 1000}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.input.Validate()
			if tc.valid && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !tc.valid && !errors.Is(err, gopay.ErrInvalidRequest) {
				t.Fatalf("expected ErrInvalidRequest, got %v", err)
			}
		})
	}
}
