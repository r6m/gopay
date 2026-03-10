package gopay

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// StartHTTPInput configures StartHTTP.
type StartHTTPInput struct {
	ProviderName string
	Payment      CreatePaymentInput
	Redirect     bool
}

// StartHTTP starts a payment using a registered provider.
//
// When Redirect is true, it sends an HTTP 302 redirect to the provider URL.
func StartHTTP(ctx context.Context, w http.ResponseWriter, r *http.Request, input StartHTTPInput) (*CreatePaymentOutput, error) {
	provider, err := GetProvider(input.ProviderName)
	if err != nil {
		return nil, fmt.Errorf("start payment: %w", err)
	}

	out, err := provider.CreatePayment(ctx, input.Payment)
	if err != nil {
		return nil, fmt.Errorf("start payment: %w", err)
	}

	if input.Redirect {
		http.Redirect(w, r, out.RedirectURL, http.StatusFound)
	}

	return out, nil
}

// CompleteHTTPInput configures CompleteHTTP.
type CompleteHTTPInput struct {
	ProviderName string
	Payment      VerifyPaymentInput
}

// CompleteHTTP parses callback values and verifies payment.
//
// It fills missing fields in Payment from callback query/form values.
func CompleteHTTP(ctx context.Context, r *http.Request, input CompleteHTTPInput) (*VerifyPaymentOutput, error) {
	provider, err := GetProvider(input.ProviderName)
	if err != nil {
		return nil, fmt.Errorf("complete payment: %w", err)
	}

	verifyInput := input.Payment
	if parseErr := r.ParseForm(); parseErr != nil {
		return nil, fmt.Errorf("complete payment: %w", NewProviderError(input.ProviderName, "parse_callback", "invalid_callback", http.StatusBadRequest, ErrCallbackInvalid))
	}
	fillVerifyInputFromValues(&verifyInput, r.Form)

	out, err := provider.VerifyPayment(ctx, verifyInput)
	if err != nil {
		return nil, fmt.Errorf("complete payment: %w", err)
	}

	return out, nil
}

func fillVerifyInputFromValues(input *VerifyPaymentInput, values url.Values) {
	if input == nil {
		return
	}
	input.PaymentID = firstNonEmpty(input.PaymentID,
		values.Get("payment_id"),
		values.Get("id"),
		values.Get("authority"),
	)
	input.ReferenceID = firstNonEmpty(input.ReferenceID,
		values.Get("reference_id"),
		values.Get("ref_id"),
		values.Get("refid"),
		values.Get("order_id"),
		values.Get("clientrefid"),
	)
	if input.Amount == 0 {
		input.Amount = parseInt64(values.Get("amount"))
	}
	if len(input.Raw) == 0 {
		input.Raw = make(map[string]string, len(values))
	}
	for key, v := range values {
		if len(v) > 0 {
			input.Raw[key] = v[0]
		}
	}
}

func parseInt64(v string) int64 {
	trimmed := strings.TrimSpace(v)
	if trimmed == "" {
		return 0
	}
	n, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil {
		return 0
	}
	return n
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
