package httpc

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

// RetryConfig is the client-level retry policy. Count is the number of
// additional attempts, so the total number of attempts is Count + 1.
// A zero Count disables retries. POST and PATCH are not retried unless
// AllowNonIdempotent is set.
type RetryConfig struct {
	Count              int
	Wait               time.Duration
	MaxWait            time.Duration
	AllowNonIdempotent bool
	DisableDefaults    bool
	Conditions         []RetryCondition
	Strategy           RetryDelayStrategy
}

// RetryConstantDelay waits the same duration before every retry.
func RetryConstantDelay(delay time.Duration) RetryDelayStrategy {
	return func(*http.Response, error, int) (time.Duration, error) {
		return delay, nil
	}
}

// ResolveRetry overlays one call's request options onto the client retry policy.
func ResolveRetry(base RetryConfig, call call) RetryConfig {
	policy := base
	if call.retryCount != nil {
		policy.Count = *call.retryCount
	}
	if policy.Count < 0 {
		policy.Count = 0
	}
	if call.retryWait != nil {
		policy.Wait = *call.retryWait
	}
	if call.retryMaxWait != nil {
		policy.MaxWait = *call.retryMaxWait
	}
	if call.allowNonIdempotent != nil {
		policy.AllowNonIdempotent = *call.allowNonIdempotent
	}
	if call.disableDefaults != nil {
		policy.DisableDefaults = *call.disableDefaults
	}
	if call.retryStrategy != nil {
		policy.Strategy = call.retryStrategy
	}
	if len(call.retryConditions) > 0 {
		policy.Conditions = append(append([]RetryCondition{}, call.retryConditions...), policy.Conditions...)
	}
	return policy
}
