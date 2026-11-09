package plan_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

func TestAc10TheRefundGoldenAndAPlanWithNoManifestBothDecode(t *testing.T) {
	golden := decodeExample(t)
	if len(golden.Manifest) == 0 || !bytes.Contains(golden.Manifest, []byte(`"job"`)) {
		t.Errorf("the refund golden must decode with its manifest, got %s", golden.Manifest)
	}
	bare, err := plan.Decode(strings.NewReader(planWith(`{"id":"x","kind":"code"}`)))
	if err != nil {
		t.Fatalf("decoding a plan with no manifest: %v", err)
	}
	if len(bare.Manifest) != 0 {
		t.Errorf("a plan with no manifest must decode with none, got %s", bare.Manifest)
	}
}

func TestAc11TheEmbeddedSchemaRefusesABrokenManifest(t *testing.T) {
	cases := map[string]string{
		"an unknown key":            `{"job":"j","users":["a"]}`,
		"an owner with unknown key": `{"job":"j","owner":{"team":"t","desk":"d"}}`,
		"a success that is text":    `{"job":"j","success":"x"}`,
		"a success with a number":   `{"job":"j","success":[7]}`,
	}
	for name, manifest := range cases {
		t.Run(name, func(t *testing.T) {
			body := `{"plan":1,"agent":"a","version":"1.0.0","manifest":` + manifest +
				`,"steps":[{"id":"x","kind":"code"}]}`
			err := plan.Validate([]byte(body))
			if err == nil || !strings.Contains(err.Error(), "/manifest") {
				t.Errorf("the schema must refuse the manifest, got %v", err)
			}
		})
	}
	promise := `{"job":"j","owner":{"team":"t","person":"p"},"success":["s"],"never":[],"riskDrivers":["r"]}`
	whole := `{"plan":1,"agent":"a","version":"1.0.0","manifest":` + promise + `,"steps":[{"id":"x","kind":"code"}]}`
	if err := plan.Validate([]byte(whole)); err != nil {
		t.Errorf("a whole manifest must pass, got %v", err)
	}
}

func TestAc12TheEmbeddedSchemaCarriesTheContractsManifest(t *testing.T) {
	if message := differsFromContract(contractPlanSchema(t), plan.ContractSchema()); message != "" {
		t.Error(message)
	}
	if !bytes.Contains(plan.ContractSchema(), []byte(`"title": "PlanManifest"`)) {
		t.Error("the embedded schema has no PlanManifest")
	}
}

func TestAc23APlanWithGrantsAndAToolConnectionDecodesAndOneWithoutDecodesBare(t *testing.T) {
	body := `{"plan":1,"agent":"a","version":"1.0.0","connections":["shop:read","payments:write"],` +
		`"steps":[{"id":"x","kind":"tool","tool":"lookup-order","access":"read","connection":"shop"}]}`
	granted, err := plan.Decode(strings.NewReader(body))
	if err != nil {
		t.Fatalf("decoding a plan with grants: %v", err)
	}
	if len(granted.Connections) != 2 || granted.Steps[0].Connection != "shop" {
		t.Errorf("the grants and the step connection must decode, got %v and %q",
			granted.Connections, granted.Steps[0].Connection)
	}
	bare, err := plan.Decode(strings.NewReader(planWith(`{"id":"x","kind":"code"}`)))
	if err != nil || bare.Connections != nil {
		t.Errorf("a plan with no grants must decode with none, got %v and %v", bare.Connections, err)
	}
	broken := strings.Replace(body, `"shop:read"`, `"shop:admin"`, 1)
	if err := plan.Validate([]byte(broken)); err == nil || !strings.Contains(err.Error(), "/connections") {
		t.Errorf("the schema must refuse a grant with an unknown access, got %v", err)
	}
}
