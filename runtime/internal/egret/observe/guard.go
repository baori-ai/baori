package observe

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
)

// maxGuardBody bounds what the connector reads from one guard API answer.
const maxGuardBody = 1 << 20

// GuardAPI reads the guard's numbers from its own API: the runs from GET /api/runs, the approvals from GET
// /api/approvals, and the guard blocks from GET /api/runs/codes. An approval is counted asked the first time it is seen
// pending and answered once it leaves the pending list, so only numbers leave the guard. The optional key is sent as a
// bearer token and never logged.
type GuardAPI struct {
	Base    string
	Client  *http.Client
	Key     string
	mu      sync.Mutex
	pending map[string]bool
	asked   int
	answer  int
}

// Counts reads the guard's numbers.
func (g *GuardAPI) Counts(ctx context.Context) (Counts, error) {
	var runs struct {
		Runs []struct {
			ID string `json:"id"`
		} `json:"runs"`
	}
	var approvals struct {
		Approvals []struct {
			ID string `json:"id"`
		} `json:"approvals"`
	}
	var codes struct {
		Codes []struct {
			Runs int `json:"runs"`
		} `json:"codes"`
	}
	for path, into := range map[string]any{"/api/runs": &runs, "/api/approvals": &approvals, "/api/runs/codes": &codes} {
		if err := g.get(ctx, path, into); err != nil {
			return Counts{}, err
		}
	}
	counts := Counts{Runs: len(runs.Runs)}
	for _, code := range codes.Codes {
		counts.GuardBlocks += code.Runs
	}
	ids := make([]string, 0, len(approvals.Approvals))
	for _, approval := range approvals.Approvals {
		ids = append(ids, approval.ID)
	}
	counts.ApprovalsAsked, counts.ApprovalsAnswered = g.track(ids)
	return counts, nil
}

func (g *GuardAPI) track(pendingNow []string) (asked, answered int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := make(map[string]bool, len(pendingNow))
	for _, id := range pendingNow {
		now[id] = true
		if !g.pending[id] {
			g.asked++
		}
	}
	for id := range g.pending {
		if !now[id] {
			g.answer++
		}
	}
	g.pending = now
	return g.asked, g.answer
}

func (g *GuardAPI) get(ctx context.Context, path string, into any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, g.Base+path, http.NoBody)
	if err != nil {
		return err
	}
	if g.Key != "" {
		request.Header.Set("Authorization", "Bearer "+g.Key)
	}
	client := g.Client
	if client == nil {
		client = http.DefaultClient
	}
	answer, err := client.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = answer.Body.Close() }()
	if answer.StatusCode != http.StatusOK {
		return fmt.Errorf("the guard answered %s with %d", path, answer.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(answer.Body, maxGuardBody)).Decode(into)
}
