package compatible

import "github.com/baori-ai/baori/runtime/internal/models/chat"

// NewEmbedder checks the base address as New does and returns the embeddings client for it.
func NewEmbedder(address, key string, doer chat.Doer) (*chat.Embedder, error) {
	base, err := Base(address)
	if err != nil {
		return nil, err
	}
	return &chat.Embedder{URL: target(base, embedPath), Named: base.Host, Key: key, Doer: doer}, nil
}
