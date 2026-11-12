package wire_test

import (
	"encoding/json"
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

func TestAMapRequestNamesThePartOfAMemoryLineAndOnlyThen(t *testing.T) {
	cases := []struct {
		request wire.MapRequest
		want    string
	}{
		{
			wire.MapRequest{Agent: "desk", Path: "notes", Part: wire.PartAbout, Context: map[string]any{}},
			`{"agent":"desk","path":"notes","part":"about","context":{}}`,
		},
		{
			wire.MapRequest{Agent: "desk", Path: "order", Context: map[string]any{}},
			`{"agent":"desk","path":"order","context":{}}`,
		},
	}
	for _, tc := range cases {
		data, err := json.Marshal(tc.request)
		if err != nil || string(data) != tc.want {
			t.Errorf("got %s, %v, want %s", data, err, tc.want)
		}
	}
}
