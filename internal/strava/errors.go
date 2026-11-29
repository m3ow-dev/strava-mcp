package strava

import (
	"errors"
	"fmt"
	"strings"
)

// Error describes a failed Strava operation. Its text keeps the shape the
// TypeScript client reported, because the tools (and the models driving them)
// recognise failures by it:
//
//	Strava API Error in <context> (<status>): <message>       HTTP failure
//	An unexpected error occurred in <context>: <cause>         anything else
type Error struct {
	// Context names the operation, e.g. "getActivityById for ID 42".
	Context string
	// Status is the HTTP status code, or 0 when no response was received.
	Status int
	// Message is the error message from the response body.
	Message string
	// Err is the underlying cause when Status is 0.
	Err error
	// Refresh is set when an expired token could not be refreshed.
	Refresh error
	// TokenValid is set when Strava refused a request although the access
	// token had not expired: the credentials are fine, and the endpoint is
	// what Strava declined (an application access tier or scope restriction).
	TokenValid bool
}

func (e *Error) Error() string {
	if e.Status == 0 {
		return fmt.Sprintf("An unexpected error occurred in %s: %v", e.Context, e.Err)
	}
	msg := fmt.Sprintf("Strava API Error in %s (%d): %s", e.Context, e.Status, e.Message)
	switch {
	case e.Refresh != nil:
		msg += fmt.Sprintf(" (token refresh failed: %v)", e.Refresh)
	case e.TokenValid && e.Status == 401:
		msg += " (the access token is valid, so refreshing it will not help)"
	}
	return msg
}

func (e *Error) Unwrap() error { return e.Err }

// SubscriptionError is returned for HTTP 402 responses. Its text starts with
// the SUBSCRIPTION_REQUIRED: marker the tools look for.
type SubscriptionError struct {
	Context string
}

func (e *SubscriptionError) Error() string {
	return fmt.Sprintf("SUBSCRIPTION_REQUIRED: Access to this feature requires a Strava subscription. Context: %s", e.Context)
}

// Helpers that classify errors the same way the TypeScript tools did by
// inspecting error messages.

// IsNotFound reports whether err is a 404 (Strava's "Record Not Found").
func IsNotFound(err error) bool {
	var apiErr *Error
	if errors.As(err, &apiErr) {
		return apiErr.Status == 404
	}
	msg := err.Error()
	return strings.Contains(msg, "Record Not Found") || strings.Contains(msg, "404")
}

// IsSubscriptionRequired reports whether err was caused by HTTP 402.
func IsSubscriptionRequired(err error) bool {
	var sub *SubscriptionError
	return errors.As(err, &sub) || strings.HasPrefix(err.Error(), "SUBSCRIPTION_REQUIRED:")
}

// IsAccessRestricted reports whether Strava refused the request although the
// access token was valid: 401 for an endpoint outside the application's
// access tier, or 403 Forbidden. Refreshing or reconnecting changes nothing;
// only a different application or scope would.
func IsAccessRestricted(err error) bool {
	var apiErr *Error
	return errors.As(err, &apiErr) && apiErr.TokenValid && (apiErr.Status == 401 || apiErr.Status == 403)
}

// IsForbidden reports whether err was caused by HTTP 403.
func IsForbidden(err error) bool {
	var apiErr *Error
	if errors.As(err, &apiErr) {
		return apiErr.Status == 403
	}
	return strings.Contains(err.Error(), "403")
}

// IsRateLimited reports whether err was caused by HTTP 429.
func IsRateLimited(err error) bool {
	var apiErr *Error
	if errors.As(err, &apiErr) {
		return apiErr.Status == 429
	}
	return strings.Contains(err.Error(), "429")
}

// HTTPStatus returns the HTTP status carried by err, or 0.
func HTTPStatus(err error) int {
	var apiErr *Error
	if errors.As(err, &apiErr) {
		return apiErr.Status
	}
	return 0
}

// ErrTokenRequired is reported when no access token is configured.
var ErrTokenRequired = errors.New("Strava access token is required.")
