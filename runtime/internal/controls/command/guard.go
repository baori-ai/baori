package command

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// answerLimit bounds what the command reads of one answer of the guard.
const answerLimit = 1 << 20

type column struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type row struct {
	Action   string            `json:"action"`
	Name     string            `json:"name"`
	Undo     string            `json:"undo"`
	UndoName string            `json:"undoName"`
	Cells    map[string]string `json:"cells"`
}

type table struct {
	Columns []column `json:"columns"`
	Rows    []row    `json:"rows"`
}

type state struct {
	Action   string    `json:"action"`
	Revision int64     `json:"revision"`
	Who      string    `json:"who"`
	At       time.Time `json:"at"`
	Reason   string    `json:"reason"`
}

// answer is what GET /api/controls and a POST give: the state, and on a read the B7 table.
type answer struct {
	State state  `json:"state"`
	Table table  `json:"table"`
	Error string `json:"error"`
}

func (a answer) row(action string) (row, bool) {
	for _, found := range a.Table.Rows {
		if found.Action == action {
			return found, true
		}
	}
	return row{}, false
}

// name gives the section 3 word of an action or a state, as the guard's table names it.
func (a answer) name(action string) string {
	for _, found := range a.Table.Rows {
		if found.Action == action {
			return found.Name
		}
		if found.Undo == action {
			return found.UndoName
		}
	}
	if action == store.ControlNone {
		return "No control"
	}
	return action
}

type body struct {
	Reason   string   `json:"reason,omitempty"`
	Revision *int64   `json:"revision,omitempty"`
	Runs     []string `json:"runs,omitempty"`
}

// caller calls the controls API of one guard with the operator key.
type caller struct {
	base   string
	key    string
	client *http.Client
	ctx    context.Context
}

func (c caller) read() (answer, error) {
	return c.call(http.MethodGet, "/api/controls", nil)
}

func (c caller) post(action string, given body) (answer, error) {
	data, err := json.Marshal(given)
	if err != nil {
		return answer{}, fmt.Errorf("guard controls: encoding the control: %w", err)
	}
	return c.call(http.MethodPost, "/api/controls/"+action, data)
}

func (c caller) call(method, path string, data []byte) (answer, error) {
	req, err := http.NewRequestWithContext(c.ctx, method, c.base+path, bytes.NewReader(data))
	if err != nil {
		return answer{}, fmt.Errorf("guard controls: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return answer{}, fmt.Errorf("guard controls: the guard at %s could not be reached: %w", c.base, err)
	}
	defer func() { _ = resp.Body.Close() }()
	var got answer
	read, _ := io.ReadAll(io.LimitReader(resp.Body, answerLimit))
	decoded := json.Unmarshal(read, &got)
	if resp.StatusCode >= http.StatusBadRequest {
		return got, refusal(resp.StatusCode, got.Error)
	}
	if decoded != nil {
		return got, fmt.Errorf("guard controls: the guard's answer is not JSON: %w", decoded)
	}
	return got, nil
}

func refusal(status int, sentence string) error {
	if sentence == "" {
		sentence = http.StatusText(status)
	}
	return fmt.Errorf("guard controls: the guard refused (%d): %s", status, sentence)
}

func printState(out io.Writer, a answer) {
	name := a.name(a.State.Action)
	if a.State.Action == store.ControlNone || a.State.Action == "" {
		_, _ = fmt.Fprintf(out, "State: %s\n", a.name(store.ControlNone))
		return
	}
	_, _ = fmt.Fprintf(out, "State: %s, applied by %s at %s\n", name, a.State.Who, a.State.At.UTC().Format(time.RFC3339))
	if a.State.Reason != "" {
		_, _ = fmt.Fprintf(out, "Reason: %s\n", a.State.Reason)
	}
	if found, ok := a.row(a.State.Action); ok {
		printRow(out, a.Table, found)
	}
}

func printRow(out io.Writer, t table, found row) {
	_, _ = fmt.Fprintf(out, "%s:\n", found.Name)
	for _, col := range t.Columns {
		_, _ = fmt.Fprintf(out, "  %s: %s\n", col.Name, found.Cells[col.ID])
	}
}
