package gopay

import (
	"errors"
)

var (
	// ErrInvalidConfig indicates provider construction/configuration is invalid.
	ErrInvalidConfig = errors.New("invalid provider config")
	// ErrInvalidRequest indicates caller input is invalid for an operation.
	ErrInvalidRequest = errors.New("invalid request")
	// ErrVerificationFailed indicates provider verification returned a failed state.
	ErrVerificationFailed = errors.New("verification failed")
	// ErrProviderRejected indicates a gateway rejected a creation request.
	ErrProviderRejected = errors.New("provider rejected request")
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
