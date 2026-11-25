package conformance_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/conformance"
)

func TestAKitNamingOneKeyTwiceIsRefused(t *testing.T) {
	var kit map[string]any
	if err := json.Unmarshal(newSigned(t).kit, &kit); err != nil {
		t.Fatal(err)
	}
	keys, _ := kit["keys"].([]any)
	kit["keys"] = append(keys, keys[0])
	twice, _ := json.Marshal(kit)
	if _, _, err := conformance.NewRunner(twice, desiredSchema(t), commonSchema(t)); !errors.Is(err, conformance.ErrKit) {
		t.Fatalf("got %v, want ErrKit", err)
	}
}

func TestAnIssueTimeWithAnOffsetIsADocumentShapeRefusal(t *testing.T) {
	s := newSigned(t)
	runner, _, err := conformance.NewRunner(s.kit, desiredSchema(t), commonSchema(t))
	if err != nil {
		t.Fatal(err)
	}
	payload := with(samplePayload(t), "issued_at", "2026-11-25T14:59:00+00:00")
	want := conformance.Verdict{Verdict: conformance.Refuse, Code: egret.ErrShape.Code, Class: conformance.ClassDocument}
	if got := runner.Check(s.envelope(t, payload)); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
