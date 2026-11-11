package connector

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/mcp/client"
)

// Secrets holds the value of each env key a connection reads, by key name, so it can be taken out of what a server
// sent before anything is printed, stored or shown.
type Secrets map[string]string

// SecretsOf reads the value of each env key the named connection reads from the guard's environment.
func SecretsOf(source Source, name string) Secrets {
	secrets := Secrets{}
	if source.Table == nil {
		return secrets
	}
	for _, read := range source.Table.Connections[name].Env {
		if value := source.Env(read.Key); value != "" {
			secrets[read.Key] = value
		}
	}
	return secrets
}

// Text takes each secret value out of a text and leaves the name of its key in its place.
func (s Secrets) Text(text string) string {
	for key, value := range s {
		text = strings.ReplaceAll(text, value, "["+key+" removed]")
	}
	return text
}

func (s Secrets) value(value any) any {
	switch held := value.(type) {
	case string:
		return s.Text(held)
	case []any:
		for at, one := range held {
			held[at] = s.value(one)
		}
		return held
	case map[string]any:
		cleaned := make(map[string]any, len(held))
		for name, one := range held {
			cleaned[s.Text(name)] = s.value(one)
		}
		return cleaned
	default:
		return value
	}
}

// JSON takes each secret value out of every text and every key of a JSON value, however the server wrote it, and
// leaves the name of its key in its place. A value with no secret in it comes back as it was sent.
func (s Secrets) JSON(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 || len(s) == 0 {
		return raw
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var decoded any
	if err := decoder.Decode(&decoded); err != nil {
		return json.RawMessage(s.Text(string(raw)))
	}
	before, err := json.Marshal(decoded)
	if err != nil {
		return json.RawMessage(s.Text(string(raw)))
	}
	after, err := json.Marshal(s.value(decoded))
	if err != nil || bytes.Equal(before, after) {
		return raw
	}
	return after
}

// Listing takes each secret value out of a server's tool list: every name, description and schema.
func (s Secrets) Listing(listing client.Listing) client.Listing {
	tools := make([]client.Tool, 0, len(listing.Tools))
	for _, tool := range listing.Tools {
		tools = append(tools, client.Tool{
			Name:         s.Text(tool.Name),
			Description:  s.Text(tool.Description),
			InputSchema:  s.JSON(tool.InputSchema),
			OutputSchema: s.JSON(tool.OutputSchema),
		})
	}
	return client.Listing{Protocol: listing.Protocol, Tools: tools}
}

// Result takes each secret value out of the answer of a call.
func (s Secrets) Result(result client.Result) client.Result {
	result.Structured, result.Content = s.JSON(result.Structured), s.JSON(result.Content)
	return result
}
