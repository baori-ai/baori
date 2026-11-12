package knowledgestep

import (
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// ErrEmbedding marks a set whose pinned embedding model is not the one its stored vectors were made with.
var ErrEmbedding = errors.New("the embedding model of a knowledge set changed")

// checkEmbedding refuses a set pinned to one embedding model while its store holds vectors of another: a changed model
// is a planned re-read, never a silent switch (6.11 guard check 12). A set with no pinned model searches by words.
func checkEmbedding(set *plan.Step, declared wire.Declaration) error {
	if set.Embedding == "" || declared.Embedding == nil || declared.Embedding.Model == set.Embedding {
		return nil
	}
	return fmt.Errorf("%w: %s is pinned to %s and its store holds vectors made with %s; plan a re-read of the "+
		"set with the new model before it is used", ErrEmbedding, set.Set, set.Embedding, declared.Embedding.Model)
}
