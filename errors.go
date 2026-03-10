package gopay

import (
	"errors"
	"fmt"
)

var (
	// ErrProviderNotFound indicates no provider was registered with the requested name.
	ErrProviderNotFound = errors.New("provider not found")
	// ErrInvalidConfig indicates provider construction/configuration is invalid.
	ErrInvalidConfig = errors.New("invalid provider config")
	// ErrInvalidRequest indicates caller input is invalid for an operation.
	ErrInvalidRequest = errors.New("invalid request")
	// ErrCallbackInvalid indicates callback/request data is malformed.
	ErrCallbackInvalid = errors.New("invalid callback")
	// ErrVerificationFailed indicates provider verification returned a failed state.
	ErrVerificationFailed = errors.New("verification failed")
	// ErrUpstreamUnavailable indicates provider upstream is unavailable or timed out.
	ErrUpstreamUnavailable = errors.New("upstream unavailable")
)

// NewProviderError creates a new ProviderError with the provided metadata.
func NewProviderError(provider, op, code string, httpStatus int, err error) error {
	if err == nil {
		err = errors.New("unknown provider error")
	}
	return &ProviderError{
		Provider:   provider,
		Op:         op,
		Code:       code,
		HTTPStatus: httpStatus,
		Err:        err,
	}
}

// WrapProviderError wraps an error with provider metadata and operation context.
func WrapProviderError(provider, op, code string, httpStatus int, err error) error {
	return fmt.Errorf("%s %s: %w", provider, op, NewProviderError(provider, op, code, httpStatus, err))
}
