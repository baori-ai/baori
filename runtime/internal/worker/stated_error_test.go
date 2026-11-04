package worker_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

const statedBody = `{"error":{"message":"x"}}`

// unusableErrors are stated failures that state nothing the guard can stand on, at the status they come with.
func unusableErrors() []struct {
	status int
	body   string
} {
	return []struct {
		status int
		body   string
	}{
		{http.StatusOK, `{"error":{}}`},
		{http.StatusOK, `{"error":{"message":""}}`},
		{http.StatusOK, `{"output":{},"error":{"message":"x"}}`},
		{http.StatusOK, `{"output":null,"error":{"message":"x"}}`},
		{http.StatusOK, `{"error":{"retryable":true}}`},
		{http.StatusBadRequest, `{"error":"x","ERROR":{}}`},
		{http.StatusBadRequest, `{"error":1,"OUTPUT":{}}`},
		{http.StatusConflict, `{"error":{"message":1,"RETRYABLE":true}}`},
		{http.StatusBadRequest, `{"error":"x"}`},
		{http.StatusBadRequest, `{"error":{}}`},
		{http.StatusConflict, `{"error":[]}`},
		{http.StatusInternalServerError, `{"error":{"message":""}}`},
		{http.StatusOK, `{"error":{"message":"x","retryable":"yes"}}`},
		{http.StatusOK, `{"error":{"message":"x"},"error":{}}`},
	}
}

// @obligation AC-47
func TestAnErrorThatStatesNothingUsableIsNoStatedFailure(t *testing.T) {
	for _, tc := range unusableErrors() {
		t.Run(tc.body, func(t *testing.T) {
			if err := callEndpoint(t, executeEndpoint, tc.status, tc.body); !errors.Is(err, wire.ErrNoAnswer) {
				t.Errorf("got %v, want no usable answer", err)
			}
		})
	}
}

// @obligation AC-47
func TestAnErrorBesideAFieldIsNoStatedFailureOnEveryEndpoint(t *testing.T) {
	bodies := map[string]string{
		mapEndpoint:       `{"input":{"a":1},"error":{"message":"x"}}`,
		conditionEndpoint: `{"result":true,"error":{"message":"x"}}`,
		outputEndpoint:    `{"output":1,"error":{"message":"x"}}`,
		fakeEndpoint:      `{"cost":{},"error":{"message":"x"}}`,
		reconcileEndpoint: `{"outcome":"done","error":{"message":"x"}}`,
	}
	for endpoint, body := range bodies {
		t.Run(endpoint, func(t *testing.T) {
			if err := callEndpoint(t, endpoint, http.StatusOK, body); !errors.Is(err, wire.ErrNoAnswer) {
				t.Errorf("got %v, want no usable answer", err)
			}
		})
	}
}

// @obligation AC-47
func TestAWholeStatedFailureIsStillOne(t *testing.T) {
	cases := []struct {
		status int
		body   string
		again  bool
	}{
		{http.StatusOK, statedBody, false},
		{http.StatusBadRequest, statedBody, false},
		{http.StatusInternalServerError, `{"error":{"message":"x","retryable":true}}`, true},
		{http.StatusOK, `{"error":{"message":"x","code":7},"extra":true}`, false},
	}
	for _, tc := range cases {
		t.Run(tc.body, func(t *testing.T) {
			err := callEndpoint(t, executeEndpoint, tc.status, tc.body)
			var stated *wire.CallError
			if !errors.As(err, &stated) || errors.Is(err, wire.ErrNoAnswer) || stated.Retryable != tc.again {
				t.Errorf("got %v, want the stated failure with retryable %v", err, tc.again)
			}
		})
	}
}

// @obligation AC-47
func TestANullErrorStatesNoFailure(t *testing.T) {
	if err := callEndpoint(t, executeEndpoint, http.StatusOK, `{"output":1,"error":null}`); err != nil {
		t.Errorf("got %v, want the answer read", err)
	}
}
