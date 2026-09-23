# gopay

`gopay` provides small Go clients for IDPay, PayPing, and Zarinpal. The root
package contains the common payment types; each gateway lives in its own
package.

## Install

```sh
go get github.com/r6m/gopay
```

## One gateway

Construct the gateway at startup. Missing credentials and invalid options
return an error immediately; the gateway validates credentials when used.

```go
gateway, err := idpay.New("idpay-api-key")
if err != nil {
    return err
}

payment, err := gateway.CreatePayment(ctx, gopay.CreatePaymentInput{
    Amount:      150000,
    CallbackURL: "https://merchant.example/callback",
    OrderID:     "order-1001",
    Description: "Invoice 1001",
})
if err != nil {
    return err
}

// Save payment.PaymentID, the order ID, and the original amount before
// redirecting the customer to payment.RedirectURL.
```

## Several gateways

Use an application-owned map when customers choose a gateway at runtime. The
library has no process-wide registry.

```go
idpayGateway, err := idpay.New(idpayKey)
if err != nil {
    return err
}
paypingGateway, err := payping.New(paypingKey)
if err != nil {
    return err
}

gateways := map[string]gopay.Provider{
    "idpay":   idpayGateway,
    "payping": paypingGateway,
}

gateway, ok := gateways[chosenGateway]
if !ok {
    return fmt.Errorf("unknown payment gateway %q", chosenGateway)
}
payment, err := gateway.CreatePayment(ctx, request)
```

## Verify a callback

Load the payment saved when it was created. Use the stored amount and IDs,
not amounts or order IDs supplied by the callback. Gateway-specific
verification requirements are validated before a network request:

| Gateway | Required `VerifyPaymentInput` fields |
| --- | --- |
| IDPay | `PaymentID`, `OrderID` |
| PayPing | `CallbackReference`, `Amount` |
| Zarinpal | `PaymentID`, `Amount` |

For PayPing, `CallbackReference` is the callback's `refid`. A nil error from
`VerifyPayment` means the gateway confirmed the payment; there is no separate
success flag. IDPay and Zarinpal set `AlreadyVerified` when the gateway reports
a repeat verification. Fulfillment and duplicate-callback handling belong in
the application's durable payment workflow.

```go
verified, err := gateway.VerifyPayment(ctx, gopay.VerifyPaymentInput{
    PaymentID:         saved.PaymentID,
    OrderID:           saved.OrderID,
    CallbackReference: callbackRef,
    Amount:            saved.Amount,
})
if err != nil {
    return err
}
_ = verified.TransactionID
```

`Amount` is passed unchanged to the gateway. Configure your application's
amount unit for the chosen gateway and use the identical amount at creation and
verification. This package currently does not convert between rials and tomans.

## Errors and raw responses

Use `errors.Is` with `ErrInvalidConfig`, `ErrInvalidRequest`,
`ErrProviderRejected`, `ErrVerificationFailed`, or `ErrUpstreamUnavailable`.
Use `errors.As(err, &providerErr)` to inspect `*gopay.ProviderError`, including
its gateway name, operation, and HTTP status. Successful outputs carry the
gateway's exact JSON response in `Raw` (`json.RawMessage`).

## Migration from v0.1

- Constructors now return `(*Provider, error)` and validate configuration at startup.
- `UseProviders` and `GetProvider` were removed; use an application-owned map.
- `VerifyPaymentInput.ReferenceID` became distinct `OrderID` and
  `CallbackReference` fields. Populate the field required by your gateway.
- A successful verification has no `Succeeded` field; check `err == nil`.
- `Raw` output fields now contain the original JSON as `json.RawMessage`.
