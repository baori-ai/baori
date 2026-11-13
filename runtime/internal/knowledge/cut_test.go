package knowledge_test

import (
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

const refundPolicy = `# Digital goods

Digital goods can be refunded within 14 days.

## After 14 days

- No refund after 14 days.
- A store credit is offered instead.

| Days | Refund |
| --- | --- |
| 0 to 14 | yes |

` + "```" + `
code block

kept whole
` + "```" + `

# Delivery

Orders ship in two days.
`

const (
	policiesFolder = "knowledge/policies"
	policiesSet    = "policies"
	internal       = "internal"
	public         = "public"
	personal       = "personal"
)

func changed() time.Time {
	return time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)
}

func policyDoc(text string) knowledge.Doc {
	return knowledge.Doc{
		ID: "knowledge/policies/refunds.md", Title: "Refund policy", Text: text,
		Source: wire.PassageSource{Name: policiesFolder}, DataClass: internal, Date: changed(),
	}
}

func TestKnowledgeGuard3EachPassageCarriesItsSourceAddressDataClassAndDate(t *testing.T) {
	passages := knowledge.Cut(policyDoc(refundPolicy))
	addresses := make([]string, 0, len(passages))
	for _, passage := range passages {
		addresses = append(addresses, passage.Address)
		if passage.Source.Name != policiesFolder || passage.DataClass != internal ||
			!passage.Date.Equal(changed()) || passage.Version == "" || !passage.Untrusted ||
			passage.Document != "knowledge/policies/refunds.md" {
			t.Fatalf("a passage carries %+v", passage)
		}
	}
	want := "Refund policy > Digital goods|Refund policy > Digital goods > After 14 days|Refund policy > Delivery"
	if strings.Join(addresses, "|") != want {
		t.Fatalf("got addresses %v", addresses)
	}
}

func TestKnowledgeCutNeverCutsAListATableOrAFencedBlockInHalf(t *testing.T) {
	passages := knowledge.Cut(policyDoc(refundPolicy))
	after := passages[1].Text
	for _, whole := range []string{
		"- No refund after 14 days.\n- A store credit is offered instead.",
		"| Days | Refund |\n| --- | --- |\n| 0 to 14 | yes |", "code block\n\nkept whole",
	} {
		if !strings.Contains(after, whole) {
			t.Fatalf("%q is not whole in %q", whole, after)
		}
	}
}

func TestKnowledgeCutALongSectionAtItsParagraphsWithNumberedAddresses(t *testing.T) {
	paragraph := strings.Repeat("word ", 150)
	passages := knowledge.Cut(policyDoc("# Long\n\n" + paragraph + "\n\n" + paragraph + "\n\n" + paragraph))
	if len(passages) != 3 || passages[1].Address != "Refund policy > Long (2)" ||
		strings.TrimSpace(passages[2].Text) != strings.TrimSpace(paragraph) {
		t.Fatalf("got %d passages, the second at %q", len(passages), passages[1].Address)
	}
}

func TestKnowledgeADocumentWithNoHeadingsIsUnstructuredAndKeepsItsTitle(t *testing.T) {
	text := "One long page.\r\n\r\nWith no headings.\n#not a heading"
	passages := knowledge.Cut(policyDoc(text))
	if !knowledge.Unheaded(wire.Document{Passages: passages}) ||
		knowledge.Unheaded(wire.Document{Passages: knowledge.Cut(policyDoc(refundPolicy))}) {
		t.Fatal("unstructured is read wrong")
	}
	if len(passages) != 1 || passages[0].Address != "Refund policy" {
		t.Fatalf("got %+v", passages)
	}
}

func TestKnowledgeAChangedDocumentIsANewVersion(t *testing.T) {
	if knowledge.Version(policyDoc("a")) == knowledge.Version(policyDoc("b")) ||
		knowledge.Version(policyDoc("a")) != knowledge.Version(policyDoc(strings.ToLower("A"))) {
		t.Fatal("versions do not follow the text")
	}
}
