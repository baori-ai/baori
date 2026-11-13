package local_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/models/local"
)

func TestAC45TheLocalEmbedderCallsTheLoopbackAddressAndRefusesAnyOther(t *testing.T) {
	e, err := local.NewEmbedder("http://127.0.0.1:11434/", "", nil)
	if err != nil || e.URL != "http://127.0.0.1:11434/v1/embeddings" {
		t.Fatalf("got %+v (%v)", e, err)
	}
	if _, err := local.NewEmbedder("https://models.example.com", "", nil); err == nil {
		t.Fatalf("a remote address was taken")
	}
}
