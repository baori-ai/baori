package egret

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// @obligation UE-07
// TestUE07TheEgretStatementReadsItsSample proves the hand-written EgretStatement reads the contract's sample, writes
// back the same JSON, and validates against protocol/egret-statement.json.
func TestUE07TheEgretStatementReadsItsSample(t *testing.T) {
	sample := readContract(t, "conformance/samples/egret-statement.json")
	statement, err := ReadEgretStatement(sample)
	if err != nil || statement.CompanyState != companyActive || statement.AuditCheckpoint.Sequence != 41 ||
		statement.Audience.Server != "env-prod-1" || len(statement.Permissions) != 1 || len(statement.SignIn) == 0 {
		t.Fatalf("got %+v, %v, want the sample read", statement, err)
	}
	if got, want := asJSONValue(t, statement), asJSONValue(t, json.RawMessage(sample)); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want the sample written back as read", got)
	}
}

// @obligation UE-07
// TestUE07AStatementOutOfItsShapeIsRefused proves a statement carrying a release digest, calls or a desired state, one
// on another contract version, one with no company state and one whose audit checkpoint is out of shape are refused.
func TestUE07AStatementOutOfItsShapeIsRefused(t *testing.T) {
	sample := string(readContract(t, "conformance/samples/egret-statement.json"))
	cases := map[string]string{
		"a release digest":  strings.Replace(sample, `"company_state"`, `"release_digest":"sha256:00","company_state"`, 1),
		"calls":             strings.Replace(sample, `"company_state"`, `"calls":[],"company_state"`, 1),
		"a desired state":   strings.Replace(sample, `"company_state"`, `"desired":{},"company_state"`, 1),
		"another version":   strings.Replace(sample, `"contract_version": "1"`+"\n}", `"contract_version": "2"`+"\n}", 1),
		"no company state":  strings.Replace(sample, `"company_state": "active"`, `"company_state": ""`, 1),
		"checkpoint 0":      strings.Replace(sample, `"sequence": 41`, `"sequence": 0`, 1),
		"a checkpoint text": strings.Replace(sample, `"sha256:7777`, `"sha256:XX77`, 1),
		"not JSON":          "{",
	}
	for name, raw := range cases {
		if raw == sample {
			t.Fatalf("%s: the sample did not change", name)
		}
		if _, err := ReadEgretStatement([]byte(raw)); err == nil {
			t.Errorf("got %s read, want it refused", name)
		}
	}
}
