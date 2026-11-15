package telemetry

import (
	"encoding/json"
	"slices"
)

const (
	keyOperation  = "gen_ai.operation.name"
	keyConnection = "baori.connection"
	keyRunInput   = "baori.run.input"
	keyStepOutput = "baori.step.output"
)

// metadataKeys are the attribute keys a span may carry whatever captureContent says: names, kinds, counts and
// outcomes, never a prompt, an answer, an input, an output, a subject id, a personal field, a header or a key.
func metadataKeys() []string {
	return []string{
		keyOperation, "gen_ai.agent.name", "gen_ai.provider.name", "gen_ai.request.model",
		"gen_ai.usage.input_tokens", "gen_ai.usage.output_tokens", "gen_ai.tool.name", "gen_ai.tool.type",
		"baori.run.id", "baori.run.outcome", "baori.run.mode", "baori.step.path", "baori.step.kind",
		"baori.step.status", "baori.model.outcome", "baori.model.attempt", "baori.cost.estimate",
		"baori.cost.amount", "baori.cost.currency", "baori.tool.outcome", "baori.tool.access",
		"baori.approval.id", "baori.approval.outcome", keyConnection,
	}
}

// contentKeys are the attribute keys that carry content, kept only with captureContent on. Their values come from the
// stored events, which already hide a subject id behind its digest and a personal field as hidden:personal.
func contentKeys() []string {
	return []string{keyRunInput, keyStepOutput}
}

func allowed(key string, capture bool) bool {
	return slices.Contains(metadataKeys(), key) || capture && slices.Contains(contentKeys(), key)
}

// gated keeps only the attributes the content rule allows: an allow-list, so a key no one listed never leaves.
func gated(spans []Span, capture bool) []Span {
	for i := range spans {
		kept := spans[i].Attrs[:0:0]
		for _, attr := range spans[i].Attrs {
			if allowed(attr.Key, capture) {
				kept = append(kept, attr)
			}
		}
		spans[i].Attrs = kept
	}
	return spans
}

// content is a stored value as JSON text for a content attribute, or nothing when there is none.
func content(key string, value any) []Attr {
	if value == nil {
		return nil
	}
	data, _ := json.Marshal(value)
	return []Attr{{Key: key, Value: string(data)}}
}
