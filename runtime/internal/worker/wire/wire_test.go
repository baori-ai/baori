package wire_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

func TestRetryableFollowsTheWorkersAnswer(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"no answer", fmt.Errorf("worker: %w", wire.ErrNoAnswer), true},
		{"worker says retry", &wire.CallError{Message: "busy", Retryable: true}, true},
		{"worker says final", &wire.CallError{Message: "busy"}, false},
		{"some other error", errors.New("other"), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := wire.Retryable(tc.err); got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCallErrorSaysTheWorkersSentence(t *testing.T) {
	err := &wire.CallError{Message: "the shop is down"}
	if got, want := err.Error(), "the shop is down"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
