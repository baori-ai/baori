package heldctx

import (
	"context"
	"log/slog"

	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

// Mapper is a worker that maps a step's input.
type Mapper interface {
	Map(ctx context.Context, req wire.MapRequest) (wire.MapResponse, error)
}

// Executor is a worker that runs a step's body.
type Executor interface {
	Execute(ctx context.Context, req wire.ExecuteRequest) (wire.ExecuteResponse, error)
}

// DriveOf gives what the held contexts read of a drive: the run, its worker as a Holder when it can hold a context,
// and the logger.
func DriveOf(run string, worker any, logger *slog.Logger) Drive {
	holder, _ := worker.(Holder)
	return Drive{Run: run, Holder: holder, Logger: logger}
}

// Map sends a /map call for a step on the scope through Send, with the context it carries filled in, and gives the
// worker's answer.
func (h *Contexts) Map(
	ctx context.Context, d Drive, s *scope.Scope, w Mapper, req wire.MapRequest,
) (wire.MapResponse, error) {
	var answer wire.MapResponse
	err := h.Send(ctx, d, s, func(sent Sent) (err error) {
		req.Context, req.Held = sent.Values, sent.Held
		answer, err = w.Map(ctx, req)
		return err
	})
	return answer, err
}

// Execute sends an /execute call for a step on the scope through Send, with the context it carries filled in, and
// gives the worker's answer.
func (h *Contexts) Execute(
	ctx context.Context, d Drive, s *scope.Scope, w Executor, req wire.ExecuteRequest,
) (wire.ExecuteResponse, error) {
	var answer wire.ExecuteResponse
	err := h.Send(ctx, d, s, func(sent Sent) (err error) {
		req.Context, req.Held = sent.Values, sent.Held
		answer, err = w.Execute(ctx, req)
		return err
	})
	return answer, err
}
