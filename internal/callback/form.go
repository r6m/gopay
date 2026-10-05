// Package callback provides bounded, unambiguous gateway form parsing.
package callback

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/r6m/gopay/v2"
)

const maxBytes = 16 << 10

// Form supports provider GET and URL-encoded POST callbacks. It rejects duplicate
// values instead of choosing between a query value and a conflicting body value.
func Form(r *http.Request) (url.Values, error) {
	if r == nil || r.URL == nil {
		return nil, fmt.Errorf("missing request: %w", gopay.ErrInvalidRequest)
	}
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		return nil, fmt.Errorf("unsupported callback method: %w", gopay.ErrInvalidRequest)
	}
	if len(r.URL.RawQuery) > maxBytes {
		return nil, fmt.Errorf("callback query too large: %w", gopay.ErrInvalidRequest)
	}
	if r.Method == http.MethodPost && !strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
		return nil, fmt.Errorf("callback requires form encoding: %w", gopay.ErrInvalidRequest)
	}
	clone := r.Clone(r.Context())
	if clone.Body != nil {
		clone.Body = http.MaxBytesReader(nil, clone.Body, maxBytes)
	}
	if err := clone.ParseForm(); err != nil {
		return nil, fmt.Errorf("parse callback: %w: %w", gopay.ErrInvalidRequest, err)
	}
	for _, values := range clone.Form {
		if len(values) != 1 || len(values[0]) > 4096 {
			return nil, fmt.Errorf("ambiguous callback: %w", gopay.ErrInvalidRequest)
		}
	}
	return clone.Form, nil
}
