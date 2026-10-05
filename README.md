# gopay

A small Go payment protocol library for Zarinpal, IDPay and PayPing.
The application owns its provider catalog, credentials, database, HTTP handlers
and settlement. gopay owns amount conversion, creation, callback parsing and
verification. There is no global registry or database dependency.

```sh
go get github.com/r6m/gopay/v2@v2.0.0
```

## One amount contract

Every public amount, including fees, is an integer **IRR** (Iranian rial).
Adapters convert to their API's unit exactly and never round.

| Provider | API | Native unit | Amount step in IRR |
| --- | --- | --- | --- |
| Zarinpal | v4, explicitly requests IRR | IRR | 1 |
| IDPay | v1.1 | IRR | 1 |
| PayPing | v3 | IRT (toman) | 10 |

For PayPing, 150,000 IRR becomes 15,000 toman on the wire; 150,001 IRR is rejected
with `ErrInvalidRequest`. Its API amount must also fit a signed 32-bit integer in
toman. Provider minimum/maximum merchant restrictions remain upstream rules.
`NativeUnit()` and `AmountStepIRR()` expose metadata for application validation
and admin displays. Each provider package also exports these constants.

## Typed initialization

```go
import (
    "github.com/r6m/gopay/v2"
    "github.com/r6m/gopay/v2/providers/zarinpal"
)

provider, err := zarinpal.New(merchantID)
if err != nil {
    return err
}
var gateway gopay.Provider = provider
```

IDPay and PayPing expose `New(apiKey)` and the same shared interface. IDPay also
supports `WithSandbox(true)`. Every constructor validates required credentials
and options. `WithHTTPClient` sets timeouts/transports and `WithBaseURL` is useful
for test servers. API calls refuse redirects even with a custom HTTP client.
Returned payment redirect links must use HTTPS.

## Generic workflow

```go
payment, err := gateway.CreatePayment(ctx, gopay.CreateInput{
    AmountIRR:   150_000,
    OrderID:     orderID,
    CallbackURL: callbackURL,
    Description: "Wallet deposit",
})
if err != nil {
    return err
}
// Persist *payment as JSON in a trusted server-side record, along with the
// gateway account/configuration version. Then redirect to payment.RedirectURL.
```

The returned `Payment` contains `Provider`, `PaymentID`, `OrderID`, `AmountIRR`
and `RedirectURL`. Persist it unchanged. IDPay and PayPing require an order ID;
use a unique application order ID. Never reconstruct the original amount from
callback parameters.

In the application's callback handler:

```go
callback, err := gateway.ParseCallback(r)
if err != nil {
    // Return an invalid-callback response.
    return
}
if callback.Status == gopay.CallbackCanceled {
    // Record the payer's reported cancellation according to your own workflow.
    // A callback alone never proves the upstream payment state.
    return
}
verification, err := gateway.VerifyPayment(r.Context(), savedPayment, *callback)
if err != nil {
    // Retry uncertain outcomes when errors.Is(err, gopay.ErrUpstreamUnavailable).
    // Keep the saved payment and parsed callback for reconciliation.
    return
}
// Atomically settle the application order once using verification.TransactionID.
// AlreadyVerified means the provider previously verified it, not that your own
// database credited the order. Check the application's settlement record.
```

Load the original payment and gateway configuration version using an
authenticated application intent identifier in your callback URL. Treat every
callback field as untrusted. Use a unique settlement record for each order and
provider account/transaction ID. Disabling a gateway account should stop creation
while still allowing existing payments to verify with their original credentials.

Callback parsing accepts bounded GET query strings and URL-encoded POST forms,
rejects duplicated fields, and never uses callback amounts for verification.
Zarinpal compares authorities; IDPay compares payment and order IDs, and its
verification response amount; PayPing v3 sends the saved payment code and verifies
the returned payment code, order ID, reference and amount. This keeps application
HTTP handlers free of provider-specific protocol branches.

## Errors and uncertain outcomes

Use `errors.Is` with `ErrInvalidConfig`, `ErrInvalidRequest`,
`ErrProviderRejected`, `ErrVerificationFailed` or `ErrUpstreamUnavailable`.
Use `errors.As` to inspect `*ProviderError` for provider, operation, code and HTTP
status. Context cancellation retains `context.Canceled`/`DeadlineExceeded`.
Transport failures and malformed upstream responses are uncertain outcomes,
not confirmation that no payment occurred. Do not automatically create another
payment after a timeout.

Zarinpal verification codes 100/101, IDPay statuses 100/101, and PayPing v3
HTTP 409 with `metaData.code: 110` normalize to confirmation with an explicit
`AlreadyVerified` flag. PayPing 202/502 means still processing and returns
`ErrUpstreamUnavailable`; retry verification with the same saved inputs.

## Migration from v0/v1

This release deliberately changes the amount and verification contracts and uses
Go's `/v2` import path.

1. Change imports to `github.com/r6m/gopay/v2` and its provider subpackages.
2. Replace `CreatePaymentInput.Amount` with `CreateInput.AmountIRR`. Convert any
   previously native-toman values to IRR exactly once in your application's data
   migration; never reinterpret existing amounts implicitly.
3. Persist the returned `Payment`, not just its payment ID, and retain the gateway
   account/configuration version used for creation.
4. Replace `VerifyPaymentInput` with `VerifyPayment(ctx, savedPayment, callback)`.
   Use the adapter's `ParseCallback` instead of inspecting provider form fields.
5. Replace `VerifyPaymentOutput.Fee` with `Verification.FeeIRR`.
6. PayPing now uses v3. Existing v2 payment requests must finish using the old v2
   adapter before switching their gateway account; v2 payment codes are not v3
   records. Never try to verify a v2 record with the new adapter.

The package no longer exposes raw gateway response bodies as public payment
records. Persist normalized records; keep credentials and audit storage in your
application.

## Protocol references and validation

- [Zarinpal official payment documentation](https://www.zarinpal.com/docs/paymentGateway/)
- [IDPay official v1.1 documentation](https://idpay.ir/web-service/v1.1/)
- [IDPay official integration example](https://github.com/idpay/idpay-php-project)
- [PayPing official OpenAPI specification](https://cdn.payping.ir/statics/openapi.json)
- [PayPing official v3 example](https://github.com/payping/Simple-PHP-Payment-V3)

Tests use local protocol fixtures and a shared create/persist/parse/verify contract
suite. They cover exact identifiers, amount conversion, callback limits and
ambiguity, correlation, repeated verification, processing states, timeout and
error classification. Live payments require merchant credentials and are not
part of the automated suite.

```sh
go test -race ./...
go vet ./...
golangci-lint run ./...
```
