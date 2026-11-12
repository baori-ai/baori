package plan_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

const refreshCommand = "cd runtime/internal/plan && go generate"

// differsFromContract says what a developer must do when the embedded copy has moved away from the contract's file.
func differsFromContract(contract, embedded []byte) string {
	if bytes.Equal(contract, embedded) {
		return ""
	}
	return "the embedded plan schema differs from packages/contract/schema/plan.json, run: " + refreshCommand
}

func contractPlanSchema(t *testing.T) []byte {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("../../.."), "packages/contract/schema/plan.json")
	if err != nil {
		t.Fatalf("reading the contract's plan schema: %v", err)
	}
	return data
}

func TestTheEmbeddedSchemaIsAByteCopyOfTheContractsSchema(t *testing.T) {
	if message := differsFromContract(contractPlanSchema(t), plan.ContractSchema()); message != "" {
		t.Error(message)
	}
}

func TestACopyOneByteAwayFromTheContractNamesTheCommandThatRefreshesIt(t *testing.T) {
	contract := contractPlanSchema(t)
	moved := bytes.Clone(contract)
	moved[len(moved)/2]++
	if message := differsFromContract(contract, moved); !strings.Contains(message, refreshCommand) {
		t.Errorf("got %q, want it to name %q", message, refreshCommand)
	}
}

// mutated gives the refund example with one change made to its decoded form.
func mutated(t *testing.T, change func(top map[string]any, steps []any)) []byte {
	t.Helper()
	var top map[string]any
	if err := json.Unmarshal(examplePlan(t), &top); err != nil {
		t.Fatalf("decoding the example: %v", err)
	}
	steps, _ := top["steps"].([]any)
	change(top, steps)
	data, err := json.Marshal(top)
	if err != nil {
		t.Fatalf("encoding the example: %v", err)
	}
	return data
}

func stepAt(t *testing.T, steps []any, index int) map[string]any {
	t.Helper()
	step, ok := steps[index].(map[string]any)
	if !ok {
		t.Fatalf("step %d is not an object", index)
	}
	return step
}

const refundIndex = 10

func TestTheRefundExamplePassesTheCheck(t *testing.T) {
	if err := plan.Validate(examplePlan(t)); err != nil {
		t.Errorf("got %v", err)
	}
}

func TestEveryCompiledPlanPassesTheCheck(t *testing.T) {
	files, err := filepath.Glob("../engine/testdata/compiled/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("listing the compiled plans: %v, %v", files, err)
	}
	for _, file := range files {
		data, err := os.ReadFile(filepath.Clean(file))
		if err != nil {
			t.Fatalf("reading %s: %v", file, err)
		}
		if err := plan.Validate(data); err != nil {
			t.Errorf("%s: %v", file, err)
		}
	}
}

func TestARefusalNamesThePathAndTheValue(t *testing.T) {
	cases := []struct {
		name   string
		change func(top map[string]any, steps []any)
		want   string
	}{
		{"a mistyped access", func(_ map[string]any, steps []any) {
			stepAt(t, steps, refundIndex)["access"] = "wirte"
		}, `/steps/10/access is "wirte", it must be one of "read", "write"`},
		{"a missing access", func(_ map[string]any, steps []any) {
			delete(stepAt(t, steps, refundIndex), "access")
		}, `/steps/10 is missing the required field "access"`},
		{"an extra tool field on a code step", func(_ map[string]any, steps []any) {
			nested, _ := stepAt(t, steps, 5)["plan"].(map[string]any)
			inner, _ := nested["steps"].([]any)
			stepAt(t, inner, 1)["tool"] = "x"
		}, `/steps/5/plan/steps/1/tool is "x", it is not allowed`},
		{"an unknown kind", func(_ map[string]any, steps []any) {
			stepAt(t, steps, 0)["kind"] = "tol"
		}, `/steps/0/kind is "tol", it must be one of "tool", "ai", "code"`},
		{"a field in the wrong case", func(_ map[string]any, steps []any) {
			step := stepAt(t, steps, refundIndex)
			step["Access"] = step["access"]
		}, `/steps/10/Access is "write", it is not allowed`},
		{"a bad agent name", func(top map[string]any, _ []any) {
			top["agent"] = "Refund Agent"
		}, `/agent is "Refund Agent", it does not match the pattern`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := plan.Validate(mutated(t, tc.change))
			if !errors.Is(err, plan.ErrInvalid) || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("got %v, want a refusal holding %s", err, tc.want)
			}
		})
	}
}

func TestTheSamePlanGetsTheSameSentenceEveryTime(t *testing.T) {
	data := mutated(t, func(top map[string]any, steps []any) {
		stepAt(t, steps, 0)["zebra"] = 1
		stepAt(t, steps, 0)["apple"] = 2
		top["zebra"] = 3
		top["apple"] = 4
	})
	first := plan.Validate(data)
	if first == nil {
		t.Fatalf("got no refusal")
	}
	for range 20 {
		check, err := plan.ValidatorOf(plan.ContractSchema())
		if err != nil {
			t.Fatalf("compiling: %v", err)
		}
		if got := check(data); got.Error() != first.Error() {
			t.Fatalf("got %q, then %q", first, got)
		}
	}
	if !strings.Contains(first.Error(), `/apple is 4`) {
		t.Errorf("got %q, want the first in the stated order", first)
	}
}

func TestStepsAreOrderedAsNumbersSoStepTenComesAfterStepTwo(t *testing.T) {
	data := mutated(t, func(_ map[string]any, steps []any) {
		stepAt(t, steps, 10)["wat"] = 1
		stepAt(t, steps, 2)["wat"] = 1
	})
	err := plan.Validate(data)
	if err == nil || !strings.Contains(err.Error(), "/steps/2/wat") {
		t.Errorf("got %v, want step 2 named first", err)
	}
}

func TestAValueNamedInARefusalIsCutAndEscaped(t *testing.T) {
	data := mutated(t, func(_ map[string]any, steps []any) {
		stepAt(t, steps, refundIndex)["access"] = "\x1b[2J" + strings.Repeat("a", 500) + "\n"
	})
	err := plan.Validate(data)
	if err == nil {
		t.Fatalf("got no refusal")
	}
	if strings.ContainsAny(err.Error(), "\x1b\n") {
		t.Errorf("got %q, want the control characters escaped", err)
	}
	if strings.Contains(err.Error(), strings.Repeat("a", 121)) || !strings.Contains(err.Error(), `\u001b`) {
		t.Errorf("got %q, want the value cut to 120 characters", err)
	}
}

func TestAFileThatIsNotJSONIsRefused(t *testing.T) {
	if err := plan.Validate([]byte("# not json")); !errors.Is(err, plan.ErrInvalid) {
		t.Errorf("got %v", err)
	}
}

func TestTheEmbeddedSchemaCompiles(t *testing.T) {
	if err := plan.SchemaCompiles(); err != nil {
		t.Errorf("got %v", err)
	}
}

func TestASchemaThatDoesNotCompileIsNotAVerdictOnAnyPlan(t *testing.T) {
	_, err := plan.ValidatorOf([]byte(`{"nope":1}`))
	if !errors.Is(err, plan.ErrSchema) {
		t.Errorf("got %v, want ErrSchema", err)
	}
}

func TestDeclaredAgentReadsOnlyANameTheContractAllows(t *testing.T) {
	cases := []struct {
		name string
		file string
		want string
		ok   bool
	}{
		{"a good name", `{"agent":"refund"}`, "refund", true},
		{"a name outside the pattern", `{"agent":"Refund Agent"}`, "", false},
		{"a name over the length", `{"agent":"` + strings.Repeat("a", 65) + `"}`, "", false},
		{"no name", `{}`, "", false},
		{"a number", `{"agent":1}`, "", false},
		{"not JSON", `nope`, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := plan.DeclaredAgent([]byte(tc.file))
			if got != tc.want || ok != tc.ok {
				t.Errorf("got %q, %v", got, ok)
			}
		})
	}
}

const checkedPlan = `{"plan":1,"agent":"demo","version":"1.0.0","steps":[{"id":"ask","kind":"approval",` +
	`"approvers":["lead"],"via":{"email":true},"condition":{"reads":["order.total"],"check":%s}}]}`

func TestTheSchemaTakesTheSixOpsOfACheckAndRefusesTheRest(t *testing.T) {
	cases := []struct {
		name  string
		check string
		valid bool
	}{
		{"over", `{"read":"a.b","op":">","value":1}`, true},
		{"at least", `{"read":"a.b","op":">=","value":1}`, true},
		{"under", `{"read":"a.b","op":"<","value":1}`, true},
		{"at most", `{"read":"a.b","op":"<=","value":1}`, true},
		{"same", `{"read":"a.b","op":"===","value":"x"}`, true},
		{"not same", `{"read":"a.b","op":"!==","value":null}`, true},
		{"a boolean value", `{"read":"a.b","op":"===","value":false}`, true},
		{"an unknown op", `{"read":"a.b","op":"==","value":1}`, false},
		{"no value", `{"read":"a.b","op":">"}`, false},
		{"an extra key", `{"read":"a.b","op":">","value":1,"also":1}`, false},
		{"an object as the value", `{"read":"a.b","op":">","value":{}}`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := plan.Validate(fmt.Appendf(nil, checkedPlan, tc.check))
			if (err == nil) != tc.valid {
				t.Errorf("got %v, want valid %v", err, tc.valid)
			}
		})
	}
}

func TestANullCheckValueSurvivesTheStoredPlan(t *testing.T) {
	first, err := plan.Decode(strings.NewReader(fmt.Sprintf(checkedPlan, `{"read":"a.b","op":"===","value":null}`)))
	if err != nil {
		t.Fatalf("decoding: %v", err)
	}
	stored, err := json.Marshal(first)
	if err != nil {
		t.Fatalf("encoding: %v", err)
	}
	if !strings.Contains(string(stored), `"value":null`) {
		t.Fatalf("got %s, want the null kept", stored)
	}
	if _, err := plan.Decode(bytes.NewReader(stored)); err != nil {
		t.Errorf("the stored plan does not decode: %v", err)
	}
}
