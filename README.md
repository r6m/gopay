# gopay

`gopay` is a small payment abstraction layer for Go with provider drivers and provider drivers and clean ergonomics.

## Packages

- `github.com/r6m/gopay`: core contracts, typed inputs/outputs, registry, errors.
- `github.com/r6m/gopay/providers/idpay`: IDPay provider driver.
- `github.com/r6m/gopay/providers/payping`: PayPing provider driver.
- `github.com/r6m/gopay/providers/zarinpal`: Zarinpal provider driver.
- `github.com/r6m/gopay`: includes root-level `StartHTTP`/`CompleteHTTP` helpers for start/callback flows.

## Install

```bash
go get github.com/r6m/gopay
```

## Quick Start

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/r6m/gopay"
	"github.com/r6m/gopay/providers/idpay"
	"github.com/r6m/gopay/providers/payping"
	"github.com/r6m/gopay/providers/zarinpal"
)

func main() {
	gopay.UseProviders(
		idpay.New("idpay-api-key"),
		payping.New("payping-token"),
		zarinpal.New("zarinpal-merchant-id"),
	)

	provider, err := gopay.GetProvider("idpay")
	if err != nil {
		log.Fatal(err)
	}

	createOut, err := provider.CreatePayment(context.Background(), gopay.CreatePaymentInput{
		Amount:      150000,
		CallbackURL: "https://merchant.example/callback",
		Description: "invoice #1001",
		OrderID:     "1001",
		Metadata: map[string]string{
			"customer_id": "42",
		},
	})
	if err != nil {
		var providerErr *gopay.ProviderError
		if errors.As(err, &providerErr) {
			log.Printf("provider=%s op=%s code=%s status=%d", providerErr.Provider, providerErr.Op, providerErr.Code, providerErr.HTTPStatus)
		}
		log.Fatal(err)
	}

	fmt.Println("Redirect user to:", createOut.RedirectURL)
}
```

## HTTP Flow Helpers (Root Package)

```go
package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/r6m/gopay"
)

func startHandler(w http.ResponseWriter, r *http.Request) {
	_, err := gopay.StartHTTP(context.Background(), w, r, gopay.StartHTTPInput{
		ProviderName: "idpay",
		Redirect:     true,
		Payment: gopay.CreatePaymentInput{
			Amount:      200000,
			CallbackURL: "https://merchant.example/callback",
			Description: "order #1002",
			OrderID:     "1002",
		},
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
}

func callbackHandler(w http.ResponseWriter, r *http.Request) {
	out, err := gopay.CompleteHTTP(context.Background(), r, gopay.CompleteHTTPInput{
		ProviderName: "idpay",
		Payment: gopay.VerifyPaymentInput{
			Amount: 200000,
		},
	})
	if err != nil {
		if errors.Is(err, gopay.ErrVerificationFailed) {
			http.Error(w, "payment failed", http.StatusUnprocessableEntity)
			return
		}
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	_ = json.NewEncoder(w).Encode(out)
}
```

## gRPC Usage Pattern

Use core provider methods directly inside your gRPC service methods.

```go
func (s *Service) CreatePayment(ctx context.Context, req *pb.CreatePaymentRequest) (*pb.CreatePaymentResponse, error) {
	provider, err := gopay.GetProvider(req.Provider)
	if err != nil {
		return nil, status.Error(codes.NotFound, "provider not found")
	}

	out, err := provider.CreatePayment(ctx, gopay.CreatePaymentInput{
		Amount:      req.Amount,
		CallbackURL: req.CallbackUrl,
		Description: req.Description,
		OrderID:     req.OrderId,
	})
	if err != nil {
		return nil, status.Error(codes.FailedPrecondition, err.Error())
	}

	return &pb.CreatePaymentResponse{
		PaymentId:   out.PaymentID,
		RedirectUrl: out.RedirectURL,
	}, nil
}

func (s *Service) VerifyPayment(ctx context.Context, req *pb.VerifyPaymentRequest) (*pb.VerifyPaymentResponse, error) {
	provider, err := gopay.GetProvider(req.Provider)
	if err != nil {
		return nil, status.Error(codes.NotFound, "provider not found")
	}

	out, err := provider.VerifyPayment(ctx, gopay.VerifyPaymentInput{
		PaymentID:   req.PaymentId,
		ReferenceID: req.ReferenceId,
		Amount:      req.Amount,
	})
	if err != nil {
		return nil, status.Error(codes.FailedPrecondition, err.Error())
	}

	return &pb.VerifyPaymentResponse{
		Succeeded:     out.Succeeded,
		TransactionId: out.TransactionID,
		CardPan:       out.CardPan,
		Fee:           out.Fee,
	}, nil
}
```

## Error Handling

Sentinel errors are returned through wraps and can be matched with `errors.Is`:

- `gopay.ErrProviderNotFound`
- `gopay.ErrInvalidConfig`
- `gopay.ErrInvalidRequest`
- `gopay.ErrCallbackInvalid`
- `gopay.ErrVerificationFailed`
- `gopay.ErrUpstreamUnavailable`

Structured detail is available with `errors.As(err, *gopay.ProviderError)`.

## Notes

- Provider constructors do not return errors by design.
- Invalid provider config is surfaced during `CreatePayment` or `VerifyPayment`.
- Amount values are represented as `int64` minor currency units.
