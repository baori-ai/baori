package openai

import "github.com/baori-ai/baori/runtime/internal/models/chat"

// embedURL is the embeddings address on the one host this adapter is pinned to.
const embedURL = "https://" + Host + "/v1/embeddings"

// NewEmbedder returns the embeddings client for a key, sending through the doer. Only the guard holds the key.
func NewEmbedder(key string, doer chat.Doer) *chat.Embedder {
	return &chat.Embedder{URL: embedURL, Named: Host, Key: key, Doer: doer}
}
