package plan_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

func TestFr1APlanCarriesItsMemoryAndKnowledgeGrants(t *testing.T) {
	body := `{"plan":1,"agent":"a","version":"1.0.0","memory":["customer-notes:read","customer-notes:write"],` +
		`"knowledge":["policies:read"],"steps":[{"id":"x","kind":"code"}]}`
	p, err := plan.Decode(strings.NewReader(body))
	if err != nil {
		t.Fatalf("decoding a plan with memory and knowledge grants: %v", err)
	}
	if !slices.Equal(p.Memory, []string{"customer-notes:read", "customer-notes:write"}) {
		t.Errorf("memory grants: got %v", p.Memory)
	}
	if !slices.Equal(p.Knowledge, []string{"policies:read"}) {
		t.Errorf("knowledge grants: got %v", p.Knowledge)
	}
	if err := plan.Validate([]byte(body)); err != nil {
		t.Errorf("validating: %v", err)
	}
}

func TestFr1TheEmbeddedSchemaRefusesAKnowledgeWriteGrant(t *testing.T) {
	body := `{"plan":1,"agent":"a","version":"1.0.0","knowledge":["policies:write"],"steps":[{"id":"x","kind":"code"}]}`
	if err := plan.Validate([]byte(body)); err == nil || !strings.Contains(err.Error(), "/knowledge") {
		t.Errorf("the schema must refuse a knowledge write grant, got %v", err)
	}
}
