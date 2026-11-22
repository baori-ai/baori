package board_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
	"github.com/baori-ai/baori/runtime/internal/brain/board"
	"github.com/baori-ai/baori/runtime/internal/brain/braintest"
)

const (
	stripe  = "stripe"
	invoice = "invoice"
	signup  = "signup"
	paid    = "paid"
	intake  = "intake"
	fresh   = "new"
)

func noon() time.Time {
	return time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
}

type broken struct {
	brain.Picture
	measures, stuck, unhandled, things bool
}

var errDown = errors.New("the database says secret-detail")

func (b broken) Measures(ctx context.Context, tenant string, now time.Time) (brain.Measures, error) {
	if b.measures {
		return brain.Measures{}, errDown
	}
	return b.Picture.Measures(ctx, tenant, now)
}

func (b broken) Stuck(ctx context.Context, tenant string, now time.Time) ([]brain.Stuck, error) {
	if b.stuck {
		return nil, errDown
	}
	return b.Picture.Stuck(ctx, tenant, now)
}

func (b broken) Unhandled(ctx context.Context, tenant string) ([]brain.Unhandled, error) {
	if b.unhandled {
		return nil, errDown
	}
	return b.Picture.Unhandled(ctx, tenant)
}

func (b broken) Things(ctx context.Context, tenant string, q brain.Query) ([]brain.Thing, string, error) {
	if b.things {
		return nil, "", errDown
	}
	return b.Picture.Things(ctx, tenant, q)
}

type shape struct {
	tool, source, kind, state, handler string
	holder                             *brain.Holder
}

func happening(s shape, keys ...brain.Key) brain.Happening {
	tool, source, kind, state, holder, handler := s.tool, s.source, s.kind, s.state, s.holder, s.handler
	return brain.Happening{
		Tool: tool, SourceID: source, At: noon(), FromKind: brain.FromTool, FromName: tool, What: "changed",
		Handler: handler, Touches: []brain.Touch{{Kind: kind, Keys: keys, State: state, Holder: holder}},
	}
}

func filled(t *testing.T) brain.Picture {
	t.Helper()
	p := braintest.NewPicture(braintest.Settings())
	agent := &brain.Holder{Kind: brain.HolderAgent, Name: "onboarding"}
	for _, h := range []brain.Happening{
		happening(shape{stripe, "evt_1", signup, fresh, intake, agent},
			brain.Key{Tool: stripe, Name: "email", Value: "digest-1", Personal: true},
			brain.Key{Tool: stripe, Name: "customer", Value: "cus_1"}),
		happening(shape{stripe, "evt_2", invoice, "open", "", agent},
			brain.Key{Tool: stripe, Name: invoice, Value: "in_1"}),
		happening(shape{"hubspot", "evt_3", invoice, paid, intake, nil},
			brain.Key{Tool: "hubspot", Name: invoice, Value: "in_2"}),
	} {
		if _, err := p.File(context.Background(), "acme", h); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func serve(t *testing.T, p brain.Picture, now time.Time, path string) *httptest.ResponseRecorder {
	t.Helper()
	return call(t, p, now, http.MethodGet, path)
}

func call(t *testing.T, p brain.Picture, now time.Time, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	handler := board.Handler(board.Deps{
		Picture: p, Settings: braintest.Settings(), Tenant: func(*http.Request) string { return "acme" },
		Now: func() time.Time { return now }, Version: "1.2.3", Installed: true,
	})
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), method, path, nil))
	return w
}

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("the body is not JSON: %v %s", err, w.Body)
	}
	return out
}
