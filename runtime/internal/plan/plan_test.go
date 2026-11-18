package plan_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

func examplePlan(t *testing.T) []byte {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("../../.."), "packages/contract/examples/refund/plan.json")
	if err != nil {
		t.Fatalf("reading the example plan: %v", err)
	}
	return data
}

func decodeExample(t *testing.T) *plan.Plan {
	t.Helper()
	p, err := plan.Decode(strings.NewReader(string(examplePlan(t))))
	if err != nil {
		t.Fatalf("decoding the example plan: %v", err)
	}
	return p
}

func findStep(t *testing.T, p *plan.Plan, path string) *plan.Step {
	t.Helper()
	var found *plan.Step
	plan.Walk(p, func(at string, s *plan.Step) {
		if at == path {
			found = s
		}
	})
	if found == nil {
		t.Fatalf("no step at path %s", path)
	}
	return found
}

// @obligation AC-1
func TestExamplePlanDecodesWithTheFieldsTheGuardUses(t *testing.T) {
	p := decodeExample(t)
	if got, want := len(p.Steps), 15; got != want {
		t.Fatalf("top-level steps: got %d, want %d", got, want)
	}
	refund := findStep(t, p, "refund")
	if got, want := refund.OrUse.ID, "manualRefund"; got != want {
		t.Errorf("refund.orUse: got %s, want %s", got, want)
	}
	if got, want := refund.Unique, []string{"order.id"}; !slices.Equal(got, want) {
		t.Errorf("refund.unique: got %v, want %v", got, want)
	}
	if got, want := findStep(t, p, "largeRefund").Binds, "refund"; got != want {
		t.Errorf("largeRefund.binds: got %s, want %s", got, want)
	}
	if got, want := findStep(t, p, "wait").For.Value, 10*time.Minute; got != want {
		t.Errorf("wait.for: got %v, want %v", got, want)
	}
}

// @obligation AC-1
func TestDecodingAndEncodingTheExampleGivesTheSameJSON(t *testing.T) {
	encoded, err := json.Marshal(decodeExample(t))
	if err != nil {
		t.Fatalf("encoding the plan: %v", err)
	}
	var got, want any
	if err := json.Unmarshal(encoded, &got); err != nil {
		t.Fatalf("reading the encoded plan: %v", err)
	}
	if err := json.Unmarshal(examplePlan(t), &want); err != nil {
		t.Fatalf("reading the example plan: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round trip differs:\n got %s\nwant %s", encoded, examplePlan(t))
	}
}

func planWith(step string) string {
	return `{"plan":1,"agent":"a","version":"1.0.0","steps":[` + step + `]}`
}

func TestDecodeKeepsTheModuleOfAPlan(t *testing.T) {
	body := `{"plan":1,"agent":"a","module":"support","version":"1.0.0","steps":[{"id":"x","kind":"code"}]}`
	p, err := plan.Decode(strings.NewReader(body))
	if err != nil {
		t.Fatalf("decoding: %v", err)
	}
	if got, want := p.Module, "support"; got != want {
		t.Errorf("module: got %q, want %q", got, want)
	}
	if err := plan.Validate([]byte(body)); err != nil {
		t.Errorf("validating: %v", err)
	}
}

func TestDecodeTakesAPlanWithNoModule(t *testing.T) {
	p, err := plan.Decode(strings.NewReader(planWith(`{"id":"x","kind":"code"}`)))
	if err != nil {
		t.Fatalf("decoding: %v", err)
	}
	if p.Module != "" {
		t.Errorf("module: got %q, want none", p.Module)
	}
}

func TestBothValidatorsRefuseAModuleThatIsNotText(t *testing.T) {
	body := `{"plan":1,"agent":"a","module":7,"version":"1.0.0","steps":[{"id":"x","kind":"code"}]}`
	if _, err := plan.Decode(strings.NewReader(body)); err == nil || !strings.Contains(err.Error(), "module") {
		t.Errorf("Decode must refuse the module, got %v", err)
	}
	err := plan.Validate([]byte(body))
	if err == nil || !strings.Contains(err.Error(), "/module") {
		t.Errorf("Validate must refuse the module, got %v", err)
	}
}

func TestTheRefundExampleHasItsModuleAtTheTopOnly(t *testing.T) {
	p := decodeExample(t)
	if got, want := p.Module, "support"; got != want {
		t.Errorf("module: got %q, want %q", got, want)
	}
	fraud := findStep(t, p, "fraud")
	if fraud.Plan == nil || fraud.Plan.Module != "" {
		t.Errorf("the inlined fraud check must have a plan and no module, got %+v", fraud.Plan)
	}
}

func TestACompiledPlanWithNoModuleDecodes(t *testing.T) {
	data, err := os.ReadFile("testdata/no-module.json")
	if err != nil {
		t.Fatalf("reading the compiled plan: %v", err)
	}
	p, err := plan.Decode(strings.NewReader(string(data)))
	if err != nil {
		t.Fatalf("decoding: %v", err)
	}
	if p.Module != "" {
		t.Errorf("module: got %q, want none", p.Module)
	}
	if err := plan.Validate(data); err != nil {
		t.Errorf("validating: %v", err)
	}
}

const nope = "nope"

// @obligation AC-1
func TestDecodeRefusesWhatTheContractDoesNotAllow(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"unknown field", `{"plan":1,"agent":"a","version":"1.0.0","steps":[],"extra":true}`, "extra"},
		{"unknown step field", planWith(`{"id":"x","kind":"code","nope":1}`), nope},
		{
			"plan 2", `{"plan":2,"agent":"a","version":"1.0.0","steps":[]}`,
			"found plan version 2, this guard reads plan version 1",
		},
		{"no version", `{"agent":"a","version":"1.0.0","steps":[]}`, "found plan version 0"},
		{"malformed", `{"plan":`, "not valid JSON"},
		{"bad duration", planWith(`{"id":"w","kind":"wait","for":"soon"}`), "soon"},
		{"duration not text", planWith(`{"id":"w","kind":"wait","for":5}`), "duration"},
		{
			"inline plan 2",
			planWith(`{"id":"f","kind":"agent","agent":"b","plan":{"plan":2,"agent":"b","version":"1.0.0","steps":[]}}`),
			"step f has plan version 2",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := plan.Decode(strings.NewReader(tc.body))
			if err == nil {
				t.Fatalf("got no error, want one containing %q", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("got %q, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestPlanVersionRefusalMatchesTheSentinel(t *testing.T) {
	_, err := plan.Decode(strings.NewReader(`{"plan":2}`))
	if !errors.Is(err, plan.ErrVersion) {
		t.Errorf("got %v, want ErrVersion", err)
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	return 0, errors.New("disk gone")
}

func TestDecodeReportsAReaderThatFails(t *testing.T) {
	_, err := plan.Decode(failingReader{})
	if err == nil || !strings.Contains(err.Error(), "disk gone") {
		t.Errorf("got %v, want the reader's error", err)
	}
}

func TestWalkYieldsNestedPaths(t *testing.T) {
	var paths []string
	plan.Walk(decodeExample(t), func(path string, _ *plan.Step) { paths = append(paths, path) })
	for _, want := range []string{"lookups.order", "fraud.history", "refund.manualRefund", "reply.templateReply"} {
		if !slices.Contains(paths, want) {
			t.Errorf("paths %v do not contain %s", paths, want)
		}
	}
}

func TestAC115APlanReadsASlowToolAndItsDeadline(t *testing.T) {
	data := `{"plan":1,"agent":"a","version":"1.0.0","steps":[{"id":"v","kind":"tool","tool":"verify","access":"read",` +
		`"slow":true,"deadline":"2h"}]}`
	p, err := plan.Decode(strings.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if s := p.Steps[0]; !s.Slow || s.Deadline.Value != 2*time.Hour {
		t.Errorf("slow %v deadline %v", s.Slow, s.Deadline)
	}
	refused := strings.Replace(data, `"slow":true,`, "", 1)
	if err := plan.Validate([]byte(refused)); err == nil {
		t.Error("a deadline without slow was valid")
	}
	if err := plan.Validate([]byte(data)); err != nil {
		t.Errorf("a slow tool was refused: %v", err)
	}
}
