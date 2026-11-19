package outbox_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/engine/outbox"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	email = "email"
	slack = "slack"
)

func TestEachChannelGetsItsOwnMessageInOrderAndAFailedWriteLeavesTheRest(t *testing.T) {
	at := time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)
	var written []store.Message
	var failures []error
	save := func(m store.Message) error {
		written = append(written, m)
		if m.Channel == email {
			return errors.New("refused")
		}
		return nil
	}
	via := map[string]any{slack: "#ops", email: "ops@example.com"}
	base := store.Message{RunID: "run_1", Path: "ask", Text: "hello"}
	channels := outbox.Save(save, func() time.Time { return at }, base, via, func(err error) {
		failures = append(failures, err)
	})
	if !slices.Equal(channels, []string{email, slack}) || len(written) != 2 || len(failures) != 1 {
		t.Fatalf("channels %v, written %+v, failures %v", channels, written, failures)
	}
	want := store.Message{RunID: "run_1", Path: "ask", Channel: slack, To: "#ops", Text: "hello", Created: at}
	if written[1] != want {
		t.Fatalf("got %+v, want %+v", written[1], want)
	}
}
