package engine_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// refundStreamDir holds the refund streams captured from main at 190c080, before a skipped approval bound its write,
// with only the ids, titles, lookup inputs and fraud reads the refund agent renamed since mapped by hand.
const refundStreamDir = "testdata/refund-streams"

// playRefund runs the refund example to its end at one order total, with the answers each total asks for.
func playRefund(b *bench, total float64) string {
	b.t.Helper()
	scriptRefund(b, total)
	runID := b.runToRest(refundPlan(b.t), refundTicket())
	if total > 100 {
		b.answer(pendingApproval(b).ID, approveWith(map[string]any{amountKey: total - 20}))
	}
	if total > 1000 {
		answerFourEyes(b)
	}
	expect(b.t, "status", b.status(runID), store.RunCompleted)
	return runID
}

// normalisedStream gives a run's events as one JSON line each, without what differs from run to run by nature: the
// timestamp, the trace, the sequence number and the message id. The children of the lookups group finish in no fixed
// order, so its events are sorted. Everything else, operation ids and digests included, stays as it was.
func normalisedStream(b *bench, runID string) []string {
	b.t.Helper()
	lines := []string{}
	first, last := -1, 0
	for i, event := range b.events(runID) {
		var fields map[string]any
		if err := json.Unmarshal([]byte(asText(b.t, event)), &fields); err != nil {
			b.t.Fatalf("reading an event: %v", err)
		}
		for _, name := range []string{"timestamp", "trace", "seq", "messageId"} {
			delete(fields, name)
		}
		lines = append(lines, asText(b.t, fields))
		if event.StepName == "lookups" {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	slices.Sort(lines[first+1 : last])
	return lines
}

func refundStreamFile(total float64) string {
	return filepath.Join(refundStreamDir, fmt.Sprintf("total-%.0f.json", total))
}

func encodedStream(t *testing.T, lines []string) []byte {
	t.Helper()
	var out bytes.Buffer
	out.WriteString("[\n")
	for i, line := range lines {
		out.WriteString(line)
		if i < len(lines)-1 {
			out.WriteString(",")
		}
		out.WriteString("\n")
	}
	out.WriteString("]\n")
	return out.Bytes()
}

func TestEveryRefundRunStaysIdenticalEventForEvent(t *testing.T) {
	for _, total := range []float64{40, 140, 1200} {
		t.Run(fmt.Sprintf("total %.0f", total), func(t *testing.T) {
			inBubble(t, func(b *bench) {
				got := encodedStream(b.t, normalisedStream(b, playRefund(b, total)))
				want, err := os.ReadFile(filepath.Clean(refundStreamFile(total)))
				if err != nil {
					b.t.Fatalf("reading the captured stream: %v", err)
				}
				if !bytes.Equal(got, want) {
					b.t.Errorf("the stream at %.0f differs from the one captured:\n%s", total, got)
				}
			})
		})
	}
}
