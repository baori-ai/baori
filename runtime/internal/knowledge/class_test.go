package knowledge_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
)

func TestKnowledgeGuard5ASourceOrDocumentLooserThanItsSetIsRefused(t *testing.T) {
	for _, at := range []knowledge.Placement{
		{Set: internal, Source: public, Name: "knowledge/faq"},
		{Set: public, Source: personal, Document: internal, Name: "refunds.md"},
		{Source: public, Name: "knowledge/faq"},
		{Set: public, Document: "open", Name: "refunds.md"},
	} {
		_, err := knowledge.ClassOf(at)
		if !errors.Is(err, knowledge.ErrLooser) || !strings.Contains(err.Error(), at.Name) {
			t.Fatalf("%+v gave %v", at, err)
		}
	}
}

func TestKnowledgeTheClassIsTheSetsThenAStricterSourceThenAStricterDocument(t *testing.T) {
	for want, at := range map[string]knowledge.Placement{
		internal: {},
		public:   {Set: public},
		personal: {Set: public, Source: personal},
		"secret": {Set: public, Source: internal, Document: "secret"},
	} {
		if got, err := knowledge.ClassOf(at); err != nil || got != want {
			t.Fatalf("%+v gave %q, %v, want %q", at, got, err, want)
		}
	}
}
