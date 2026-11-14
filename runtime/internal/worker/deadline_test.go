package worker_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/worker"
	"github.com/baori-ai/baori/runtime/internal/worker/wire"
)

func TestAC9AWorkerAnsweringAt45sUnderA60sStepFinishesAndNoDeadlineStillCutsAt30s(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		vendor := vendortest.New("worker.test")
		defer vendor.Close()
		slow := vendortest.Answer{Delay: 45 * time.Second, Body: `{"input":{"a":1}}`}
		vendor.Script(slow, slow, vendortest.Answer{})
		client := worker.Over("https://worker.test", vendor.Transport())
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		start := time.Now()
		answer, err := client.Map(ctx, wire.MapRequest{})
		input, _ := answer.Input.(map[string]any)
		if err != nil || input["a"] != 1.0 || time.Since(start) != 45*time.Second {
			t.Errorf("the call must finish at 45s, got %+v %v after %s", answer, err, time.Since(start))
		}
		start = time.Now()
		if _, err := client.Map(context.Background(), wire.MapRequest{}); err == nil ||
			time.Since(start) != 30*time.Second {
			t.Errorf("with no deadline the default must cut at 30s, got %v after %s", err, time.Since(start))
		}
		if err := client.Health(context.Background()); err != nil {
			t.Errorf("health within the deadline must answer, got %v", err)
		}
	})
}
