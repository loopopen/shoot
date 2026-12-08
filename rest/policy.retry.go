package rest

import (
	"net/http"
	"time"
)

// RetryCondition reports whether a finished attempt should be retried.
// resp is nil when the transport fails before a response arrives.
type RetryCondition func(resp *http.Response, err error) bool

// RetryDelayStrategy chooses how long to wait after a failed attempt.
// attempt is the 1-based index of the attempt that just failed.
type RetryDelayStrategy func(resp *http.Response, err error, attempt int) (time.Duration, error)

// RetryPolicy is the client-level retry policy. Count is the number of
// additional attempts, so the total number of attempts is Count + 1.
// A zero Count disables retries. POST and PATCH are not retried unless
// AllowNonIdempotent is set.
type RetryPolicy struct {
	Count              int                // Additional attempts after the first; zero disables retries.
	Wait               time.Duration      // Base delay for default backoff; zero uses 100ms.
	MaxWait            time.Duration      // Cap for default backoff; zero uses 2s.
	AllowNonIdempotent bool               // Allows retries for methods outside the idempotent set.
	DisableDefaults    bool               // Disables the built-in status and network-error conditions.
	Conditions         []RetryCondition   // Additional conditions; any true result selects a retry.
	Strategy           RetryDelayStrategy // Chooses delay; Retry-After on 429 or 503 takes precedence.
}

// RetryConstantDelay waits the same duration before every retry.
func RetryConstantDelay(delay time.Duration) RetryDelayStrategy {
	return func(*http.Response, error, int) (time.Duration, error) {
		return delay, nil
	}
}

// resolveRetryPolicy overlays one call's retry options onto the client policy.
func resolveRetryPolicy(base RetryPolicy, overrides retryOverrides) RetryPolicy {
	policy := base
	if overrides.retryCount != nil {
		policy.Count = *overrides.retryCount
	}
	if policy.Count < 0 {
		policy.Count = 0
	}
	if overrides.retryWait != nil {
		policy.Wait = *overrides.retryWait
	}
	if overrides.retryMaxWait != nil {
		policy.MaxWait = *overrides.retryMaxWait
	}
	if overrides.allowNonIdempotent != nil {
		policy.AllowNonIdempotent = *overrides.allowNonIdempotent
	}
	if overrides.disableDefaults != nil {
		policy.DisableDefaults = *overrides.disableDefaults
	}
	if overrides.retryStrategy != nil {
		policy.Strategy = overrides.retryStrategy
	}
	if len(overrides.retryConditions) > 0 {
		policy.Conditions = append(append([]RetryCondition{}, overrides.retryConditions...), policy.Conditions...)
	}
	return policy
}
