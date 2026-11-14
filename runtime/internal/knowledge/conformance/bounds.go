package conformance

import (
	"context"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/suite"
)

// refund is the word the bounds checks search for.
const refund = "refund"

// hostileQuestions are search texts that try to break out of a full-text query or of SQL.
func hostileQuestions() []string {
	return []string{
		`refund' OR '1'='1`, `refund"; DROP TABLE knowledge_passages; --`, `refund* NEAR(a b) OR NOT x`,
		`refund & !x | (y <-> z)`, `"unbalanced refund`, `refund\x00`, `%_% refund`, `) OR 1=1 --`,
	}
}

func hostile(t suite.T, d wire.Driver) {
	t.Helper()
	stored(t, d, tenantA, documentOf(policies, "folder", "refunds.md", "refund within 14 days"))
	stored(t, d, tenantA, documentOf(contract, "drive", "c42.md", "refund contract"))
	stored(t, d, tenantB, documentOf(policies, "folder", "other.md", "refund for tenant b"))
	for _, asked := range hostileQuestions() {
		found, err := d.SearchWords(context.Background(), wire.Search{Tenant: tenantA, Set: policies, Words: asked})
		if err != nil {
			t.Fatalf("the search %q failed: %v", asked, err)
		}
		for _, passage := range found {
			if passage.Document != "refunds.md" {
				t.Fatalf("the search %q widened to %s", asked, passage.Document)
			}
		}
	}
}

func limited(t suite.T, d wire.Driver) {
	t.Helper()
	for i := range 30 {
		name := fmt.Sprintf("refund-%02d.md", i)
		stored(t, d, tenantA, documentOf(policies, "folder", name, refund+" rule number "+name))
	}
	found, err := d.SearchWords(context.Background(), wire.Search{Tenant: tenantA, Set: policies, Words: refund, Limit: 5})
	if err != nil || len(found) == 0 || len(found) > 5 {
		t.Fatalf("a search limited to 5 gave %d passages (%v)", len(found), err)
	}
}
