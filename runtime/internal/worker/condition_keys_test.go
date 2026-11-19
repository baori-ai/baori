package worker_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

func conditionAnswering(t *testing.T, body string) (wire.ConditionResponse, error) {
	t.Helper()
	client, stub := serveStub(t)
	stub.On(stepPath, workertest.Script{
		Condition: func(wire.ConditionRequest) (wire.ConditionResponse, error) {
			return wire.ConditionResponse{}, &workertest.RawAnswer{Status: http.StatusOK, Body: body}
		},
	})
	return client.Condition(context.Background(), wire.ConditionRequest{Path: stepPath})
}

// @obligation AC-41
func TestConditionTakesNoResultFromACaseVariantKey(t *testing.T) {
	bodies := []string{
		`{"RESULT":false}`, `{"Result":false}`, `{"RESULT":true}`, `{"rESULT":false}`, `{"result":null,"RESULT":false}`,
		`{"RESULT":false,"result":null}`, `{"result":"false","RESULT":false}`,
		`{"result":true,"RESULT":false}`, `{"RESULT":false,"result":true}`, `{"result":false,"RESULT":true}`,
	}
	for _, body := range bodies {
		t.Run(body, func(t *testing.T) {
			if got, err := conditionAnswering(t, body); !errors.Is(err, wire.ErrNoAnswer) {
				t.Errorf("got %v, %v, want no usable answer", got, err)
			}
		})
	}
}

// @obligation AC-41
func TestConditionReadsTheExactKeyWhateverIsBesideIt(t *testing.T) {
	bodies := map[string]bool{
		`{"result":false,"result":true}`:  true,
		`{"result":true,"result":false}`:  false,
		`{"result":true,"value":"other"}`: true,
	}
	for body, want := range bodies {
		t.Run(body, func(t *testing.T) {
			got, err := conditionAnswering(t, body)
			if err != nil || got.Result != want {
				t.Errorf("got %v, %v, want %v", got, err, want)
			}
		})
	}
}

// @obligation AC-41
func TestTheLastOfASameKeyDuplicateDecidesEvenWhenItIsNoBoolean(t *testing.T) {
	if got, err := conditionAnswering(t, `{"result":false,"result":null}`); !errors.Is(err, wire.ErrNoAnswer) {
		t.Errorf("got %v, %v, want no usable answer", got, err)
	}
}
