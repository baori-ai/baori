package rest

import (
	"errors"
	"math/rand/v2"
	"time"
)

// Retry is the backoff: Attempts in all, waiting Base doubled each time up to Ceiling, each wait drawn by Jitter. A
// provider's Retry-After replaces the drawn wait.
type Retry struct {
	Attempts int
	Base     time.Duration
	Ceiling  time.Duration
	// Jitter draws the wait from the capped exponential; nil is full jitter, a uniform draw from zero to the cap.
	Jitter func(capped time.Duration) time.Duration
}

// The default backoff.
const (
	DefaultAttempts = 5
	DefaultBase     = 200 * time.Millisecond
	DefaultCeiling  = 10 * time.Second
)

func (r Retry) filled() Retry {
	if r.Attempts <= 0 {
		r.Attempts = DefaultAttempts
	}
	if r.Base <= 0 {
		r.Base = DefaultBase
	}
	if r.Ceiling <= 0 {
		r.Ceiling = DefaultCeiling
	}
	if r.Jitter == nil {
		r.Jitter = full
	}
	return r
}

func full(capped time.Duration) time.Duration {
	return rand.N(capped + 1) //nolint:gosec // backoff jitter needs no secure randomness
}

// Capped is the cap of the wait after the attempt: Base doubled for each attempt before it, at most Ceiling.
func (r Retry) Capped(attempt int) time.Duration {
	filled := r.filled()
	wait := filled.Base
	for range attempt - 1 {
		if wait >= filled.Ceiling {
			break
		}
		wait *= 2
	}
	return min(wait, filled.Ceiling)
}

// backoff gives the wait before the next attempt and whether there is one: only a retried failure with attempts left
// gets one, waiting the provider's Retry-After when it named one, else a jittered draw under the cap.
func backoff(err error, attempt int, retry Retry) (time.Duration, bool) {
	var refused *Error
	if !Retried(err) || attempt >= retry.Attempts || !errors.As(err, &refused) {
		return 0, false
	}
	if refused.after > 0 {
		return refused.after, true
	}
	return min(retry.Jitter(retry.Capped(attempt)), retry.Capped(attempt)), true
}
