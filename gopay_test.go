package gopay_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/r6m/gopay"
)

type stubProvider struct {
	name string
}

func (s stubProvider) Name() string {
	return s.name
}

func (s stubProvider) CreatePayment(context.Context, gopay.CreatePaymentInput) (*gopay.CreatePaymentOutput, error) {
	return &gopay.CreatePaymentOutput{
		PaymentID:   "pmt-1",
		RedirectURL: "https://example.com",
	}, nil
}

func (s stubProvider) VerifyPayment(context.Context, gopay.VerifyPaymentInput) (*gopay.VerifyPaymentOutput, error) {
	return &gopay.VerifyPaymentOutput{
		Succeeded: true,
	}, nil
}

var providerSeq int64

func uniqueProviderName(prefix string) string {
	id := atomic.AddInt64(&providerSeq, 1)
	return fmt.Sprintf("%s-%d", prefix, id)
}

func TestUseProvidersAndGetProvider(t *testing.T) {
	t.Helper()
	name := uniqueProviderName("registry")
	gopay.UseProviders(stubProvider{name: name})

	got, err := gopay.GetProvider(name)
	if err != nil {
		t.Fatalf("GetProvider() error = %v", err)
	}
	if got.Name() != name {
		t.Fatalf("provider name mismatch: got=%s want=%s", got.Name(), name)
	}
}

func TestGetProviderNotFound(t *testing.T) {
	t.Helper()
	_, err := gopay.GetProvider(uniqueProviderName("missing"))
	if !errors.Is(err, gopay.ErrProviderNotFound) {
		t.Fatalf("expected ErrProviderNotFound, got: %v", err)
	}
}

func TestUseProvidersDuplicatePanics(t *testing.T) {
	t.Helper()
	name := uniqueProviderName("dup")
	defer func() {
		if recover() == nil {
			t.Fatalf("expected panic on duplicate provider registration")
		}
	}()
	gopay.UseProviders(stubProvider{name: name}, stubProvider{name: name})
}

func TestProviderErrorIsAndAs(t *testing.T) {
	t.Helper()
	err := fmt.Errorf("wrapped: %w", gopay.NewProviderError("idpay", "verify_payment", "failed", 422, gopay.ErrVerificationFailed))

	if !errors.Is(err, gopay.ErrVerificationFailed) {
		t.Fatalf("expected errors.Is to match ErrVerificationFailed")
	}

	var providerErr *gopay.ProviderError
	if !errors.As(err, &providerErr) {
		t.Fatalf("expected errors.As to return ProviderError")
	}
	if providerErr.Provider != "idpay" || providerErr.Op != "verify_payment" {
		t.Fatalf("unexpected provider error metadata: %+v", providerErr)
	}
	if !strings.Contains(providerErr.Error(), "provider=idpay") {
		t.Fatalf("error() does not include provider metadata: %s", providerErr.Error())
	}
}

func TestCreatePaymentInputValidate(t *testing.T) {
	t.Helper()
	tests := []struct {
		name  string
		input gopay.CreatePaymentInput
		valid bool
	}{
		{
			name: "valid input",
			input: gopay.CreatePaymentInput{
				Amount:      1000,
				CallbackURL: "https://example.com/callback",
			},
			valid: true,
		},
		{
			name: "invalid amount",
			input: gopay.CreatePaymentInput{
				Amount:      0,
				CallbackURL: "https://example.com/callback",
			},
			valid: false,
		},
		{
			name: "missing callback",
			input: gopay.CreatePaymentInput{
				Amount:      100,
				CallbackURL: "",
			},
			valid: false,
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			err := tc.input.Validate()
			if tc.valid && err != nil {
				t.Fatalf("Validate() unexpected error: %v", err)
			}
			if !tc.valid && !errors.Is(err, gopay.ErrInvalidRequest) {
				t.Fatalf("Validate() expected ErrInvalidRequest, got: %v", err)
			}
		})
	}
}

func TestVerifyPaymentInputValidate(t *testing.T) {
	t.Helper()
	tests := []struct {
		name  string
		input gopay.VerifyPaymentInput
		valid bool
	}{
		{
			name: "valid with payment id",
			input: gopay.VerifyPaymentInput{
				PaymentID: "p-1",
				Amount:    1000,
			},
			valid: true,
		},
		{
			name: "valid with reference id",
			input: gopay.VerifyPaymentInput{
				ReferenceID: "r-1",
				Amount:      1000,
			},
			valid: true,
		},
		{
			name: "missing both ids",
			input: gopay.VerifyPaymentInput{
				Amount: 1000,
			},
			valid: false,
		},
		{
			name: "negative amount",
			input: gopay.VerifyPaymentInput{
				PaymentID: "p-1",
				Amount:    -1,
			},
			valid: false,
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			err := tc.input.Validate()
			if tc.valid && err != nil {
				t.Fatalf("Validate() unexpected error: %v", err)
			}
			if !tc.valid && !errors.Is(err, gopay.ErrInvalidRequest) {
				t.Fatalf("Validate() expected ErrInvalidRequest, got: %v", err)
			}
		})
	}
}
