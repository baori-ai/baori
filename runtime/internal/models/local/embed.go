package local

import (
	"strings"

	"github.com/baori-ai/baori/runtime/internal/models/chat"
)

// embedPath is the OpenAI-compatible embeddings path a local server answers.
const embedPath = "/v1/embeddings"

// NewEmbedder checks the address as New does and returns the embeddings client for it.
func NewEmbedder(address, key string, doer chat.Doer) (*chat.Embedder, error) {
	client, err := New(address, key, doer)
	if err != nil {
		return nil, err
	}
	target := strings.TrimSuffix(client.chat.URL, path) + embedPath
	return &chat.Embedder{URL: target, Named: client.chat.Named, Key: key, Doer: doer, Words: client.chat.Words}, nil
}
