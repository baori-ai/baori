package local_test

import (
	"net/http"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/models"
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

func TestAC68AC69AnEmbeddingsCallSaysThatNothingAnswersAndWhichModelsThereAre(t *testing.T) {
	away := closed(t)
	if got := embedded(t, away); got.Outcome != models.OutcomeTransient || got.Reason != nothingAt(away) {
		t.Errorf("AC-68 with nothing there an embeddings call gave %+v", got)
	}
	address := (&shelf{status: http.StatusNotFound, list: listing(`{"data":[{"id":"nomic-embed-text"}]}`)}).start(t)
	want := hostOf(address) + " does not have " + asked +
		"; it has: nomic-embed-text. Put one of these in config/models.ts."
	if got := embedded(t, address); got.Outcome != models.OutcomeRefused || got.Reason != want {
		t.Errorf("AC-69 an embeddings call for a model it does not have gave %+v, want %s", got, want)
	}
}
