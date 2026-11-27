package runlog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/baori-ai/baori/runtime/internal/contract"
)

// @obligation AC-27 EF-16
// TestEF16AC27EachRunKeepsStepCodeTraceAndATrimmedAnswer proves a test run keeps each step's name, code, trace and
// the service answer trimmed to 2048 characters, marked outside text, in step order.
func TestEF16AC27EachRunKeepsStepCodeTraceAndATrimmedAnswer(t *testing.T) {
	store, _ := newStore(t)
	w := writerFor(store, TestEnvironment)
	long := strings.Repeat("é", MaxAnswer+300)
	record(t, w, runOne, start, Step{Step: "crm:find_contact", TraceID: traceA, At: start, Answer: long})
	record(t, w, runOne, start, Step{Step: "mail send", Code: "Reach-Refused", At: start.Add(time.Second)})
	got := readAll(t, store, TestEnvironment)
	shapedLog(t, got)
	if len(got.Runs) != 1 || len(got.Runs[0].Steps) != 2 {
		t.Fatalf("got %+v, want one run of two steps", got)
	}
	firstStepKept(t, got.Runs[0].Steps[0])
	if second := got.Runs[0].Steps[1]; second.Index != 1 || second.Step != "mail-send" || second.Code != "reach-refused" ||
		second.TraceID != emptyTrace || second.Answer != nil {
		t.Fatalf("got second step %+v", second)
	}
}

func firstStepKept(t *testing.T, first contract.RunLogStepDef) {
	t.Helper()
	if first.Index != 0 || first.Step != "crm:find_contact" || first.Code != codeOK || first.TraceID != traceA {
		t.Fatalf("got first step %+v", first)
	}
	if first.Answer == nil || utf8.RuneCountInString(first.Answer.Text) != MaxAnswer ||
		string(first.Answer.OutsideText) != "true" {
		t.Fatalf("got answer %+v, want 2048 characters marked outside text", first.Answer)
	}
}

// @obligation AC-27 EF-16
// TestEF16AC27KnownSecretsAreWithheldByValueInEveryEnvironment proves a secret the guard holds never reaches the
// file, as it is or as JSON writes it, in a step name, a code or an answer, in test, staging and production.
func TestEF16AC27KnownSecretsAreWithheldByValueInEveryEnvironment(t *testing.T) {
	for _, environment := range []string{TestEnvironment, envStage, envProd} {
		store, _ := newStore(t)
		w := writerFor(store, environment)
		record(t, w, runOne, start, Step{
			Step: "call/" + secretA, Code: "bad-" + secretA, TraceID: traceA, At: start,
			Answer: map[string]any{"note": "key " + secretA, "other": quotedSc},
		})
		record(t, w, runOne, start, Step{Step: "text", At: start, Answer: "raw " + secretA + " and " + quotedSc})
		files, _ := filepath.Glob(filepath.Join(store.Dir, environment, "*.json"))
		for _, file := range files {
			raw, _ := os.ReadFile(file) //nolint:gosec // a test file
			if strings.Contains(string(raw), secretA) || strings.Contains(string(raw), `pa\"ss\\word`) ||
				strings.Contains(string(raw), quotedSc) {
				t.Fatalf("%s: the file holds a secret: %s", environment, raw)
			}
		}
		got := readAll(t, store, environment)
		shapedLog(t, got)
		if step := got.Runs[0].Steps[0]; step.Step != "call/withheld" || step.Code != "bad-withheld" {
			t.Fatalf("%s: got %+v, want the secret withheld in the name and code", environment, step)
		}
		if environment == TestEnvironment && !holds(t, got, Withheld) {
			t.Fatalf("got %+v, want the withheld mark in the test answer", got)
		}
	}
}

// @obligation AC-27 EF-16
// TestEF16AC27SecretFieldsAreWithheldByName proves a field whose name marks a secret is withheld at any depth, even
// when the guard does not know its value.
func TestEF16AC27SecretFieldsAreWithheldByName(t *testing.T) {
	store, _ := newStore(t)
	w := writerFor(store, TestEnvironment)
	answer := `{"user":"ann","Authorization":"Bearer abc","nested":[{"api_key":"k1","x-refresh-token":"t1"}]}`
	record(t, w, runOne, start, Step{Step: "s", At: start, Answer: answer})
	got := readAll(t, store, TestEnvironment)
	text := got.Runs[0].Steps[0].Answer.Text
	for _, leaked := range []string{"Bearer abc", "k1", "t1"} {
		if strings.Contains(text, leaked) {
			t.Fatalf("got %s, want %s withheld", text, leaked)
		}
	}
	if !strings.Contains(text, "ann") {
		t.Fatalf("got %s, want the plain field kept", text)
	}
}

// @obligation AC-27 EF-16
// TestEF16AC27BodiesOnlyInTestAndProductionHoldsMetadataOnly proves staging and production keep no answer on disk
// or in a read, and a production file planted with an answer is still read as metadata only.
func TestEF16AC27BodiesOnlyInTestAndProductionHoldsMetadataOnly(t *testing.T) {
	for _, environment := range []string{envStage, envProd} {
		store, _ := newStore(t)
		w := writerFor(store, environment)
		record(t, w, runOne, start, Step{Step: "s", TraceID: traceA, At: start, Answer: "the customer's body"})
		files, _ := filepath.Glob(filepath.Join(store.Dir, environment, "*.json"))
		raw, _ := os.ReadFile(files[0])
		if strings.Contains(string(raw), "customer") || strings.Contains(string(raw), "answer") {
			t.Fatalf("%s: got %s, want metadata only", environment, raw)
		}
		answer := `"answer":{"text":"planted","outside_text":true},"recorded_at"`
		planted := strings.Replace(string(raw), `"recorded_at"`, answer, 1)
		if err := os.WriteFile(files[0], []byte(planted), 0o600); err != nil { //nolint:gosec // a file the test made
			t.Fatal(err)
		}
		got := readAll(t, store, environment)
		shapedLog(t, got)
		if holds(t, got, "planted") || got.Runs[0].Steps[0].TraceID != traceA {
			t.Fatalf("%s: got %+v, want metadata only", environment, got)
		}
	}
}

// @obligation AC-27 AC-43 EF-16
// TestEF16AC27SizeCapsHold proves a run takes at most 200 steps, a step whose answer would pass the run cap is kept
// without it, and the oldest runs are deleted while the environment passes its cap.
func TestEF16AC27SizeCapsHold(t *testing.T) {
	store, _ := newStore(t)
	w := writerFor(store, TestEnvironment)
	for i := range MaxSteps + 5 {
		record(t, w, "long", start, Step{Step: "s", At: start.Add(time.Duration(i) * time.Millisecond)})
	}
	if got := readAll(t, store, TestEnvironment); len(got.Runs[0].Steps) != MaxSteps {
		t.Fatalf("got %d steps, want %d", len(got.Runs[0].Steps), MaxSteps)
	}

	store, _ = newStore(t)
	store.runCap = 600
	w = writerFor(store, TestEnvironment)
	record(t, w, "capped", start, Step{Step: "s", At: start, Answer: strings.Repeat("a", 1000)})
	if got := readAll(t, store, TestEnvironment); len(got.Runs[0].Steps) != 1 || got.Runs[0].Steps[0].Answer != nil {
		t.Fatalf("got %+v, want the step kept without its answer", got.Runs[0].Steps)
	}

	store, _ = newStore(t)
	store.envCap = 1200
	w = writerFor(store, TestEnvironment)
	for i := range 6 {
		started := start.Add(time.Duration(i) * time.Minute)
		record(t, w, "run-"+string(rune('a'+i)), started, Step{Step: "s", At: started, Answer: strings.Repeat("b", 300)})
	}
	got := readAll(t, store, TestEnvironment)
	if len(got.Runs) == 0 || len(got.Runs) >= 6 || got.Runs[0].RunID != "run-f" {
		t.Fatalf("got %d runs (newest %v), want the oldest deleted and the newest kept", len(got.Runs), got.Runs)
	}
}

// @obligation AC-27 EF-16
// TestEF16AC27ReadPagesNewestFirstByCursorAndRunID proves a read gives runs newest first, at most limit, with a
// cursor that reads on, and one run when run_id is named.
func TestEF16AC27ReadPagesNewestFirstByCursorAndRunID(t *testing.T) {
	store, _ := newStore(t)
	w := writerFor(store, TestEnvironment)
	for i, id := range []string{"r1", "r2", "r3"} {
		started := start.Add(time.Duration(i) * time.Minute)
		record(t, w, id, started, Step{Step: "s", At: started})
	}
	first, err := store.Read(Query{Environment: TestEnvironment, Limit: 2})
	if err != nil || len(first.Runs) != 2 || first.Runs[0].RunID != "r3" || first.NextCursor == nil {
		t.Fatalf("got %+v, %v, want r3 and r2 with a cursor", first, err)
	}
	shapedLog(t, first)
	rest, _ := store.Read(Query{Environment: TestEnvironment, Limit: 2, Since: string(*first.NextCursor)})
	if len(rest.Runs) != 1 || rest.Runs[0].RunID != "r1" || rest.NextCursor != nil {
		t.Fatalf("got %+v, want r1 and no cursor", rest)
	}
}

// @obligation AC-27 EF-16
// TestEF16AC27ReadNamesOneRunAndKeepsPathsSafe proves a read naming run_id gives that run only, an environment that
// is not a name is refused, and a run id the contract does not allow is made safe before it names a file.
func TestEF16AC27ReadNamesOneRunAndKeepsPathsSafe(t *testing.T) {
	store, _ := newStore(t)
	w := writerFor(store, TestEnvironment)
	for _, id := range []string{"r1", "r2"} {
		record(t, w, id, start, Step{Step: "s", At: start})
	}
	one, _ := store.Read(Query{Environment: TestEnvironment, Limit: 5, RunID: "r2"})
	if len(one.Runs) != 1 || one.Runs[0].RunID != "r2" {
		t.Fatalf("got %+v, want r2 only", one)
	}
	if _, err := store.Read(Query{Environment: "../etc", Limit: 1}); err == nil {
		t.Fatal("want an environment that is not a name refused")
	}
	if err := w.Record("weird id/../x", start, Step{Step: "s", At: start}); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.Read(Query{Environment: TestEnvironment, Limit: 5, RunID: "weird_id____x"}); len(got.Runs) != 1 {
		t.Fatalf("got %+v, want the run id made safe", got)
	}
}
