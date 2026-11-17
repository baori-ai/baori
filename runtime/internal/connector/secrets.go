package connector

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/connector/vendorwire"
	"github.com/baori-ai/baori/runtime/internal/mcp/client"
	"github.com/baori-ai/baori/runtime/internal/sigv4"
)

// The plain settings an AWS Signature Version 4 sign-in reads besides its key and secret: the one bucket, the
// region and whether the bucket is addressed in the host or the path.
const (
	settingAccount    = "account"
	settingRegion     = "region"
	settingAddressing = "addressing"
)

// sigV4 keeps a call in the connection's one bucket and signs it with AWS Signature Version 4 at the guard's time.
// Each signature is kept as a secret, in one of sixteen places chosen by its first digit, so none is ever shown.
func (s *SignIn) sigV4(request *http.Request) error {
	if err := vendorwire.Bucketed(request.URL, s.settings[settingAccount], s.settings[settingAddressing]); err != nil {
		return fmt.Errorf("connection %s: %w", s.connection, err)
	}
	signature, err := sigv4.SignHTTP(request, sigv4.Scope{
		AccessKey: s.settings[settingKey], Secret: s.settings[settingSecret], Region: s.settings[settingRegion],
		Service: s.declared.SigV4, Time: s.now(),
	})
	if err != nil {
		return fmt.Errorf("%w: connection %s: the call could not be signed", ErrSignIn, s.connection)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.secrets[s.connection+" signature "+signature[:1]] = signature
	return nil
}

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

// value gives a decoded JSON value with each secret taken out of every text and every key, and whether any was in it.
func (s Secrets) value(value any) (any, bool) {
	switch held := value.(type) {
	case string:
		cleaned := s.Text(held)
		return cleaned, cleaned != held
	case []any:
		found := false
		for at, one := range held {
			cleaned, changed := s.value(one)
			held[at], found = cleaned, found || changed
		}
		return held, found
	case map[string]any:
		found := false
		cleaned := make(map[string]any, len(held))
		for name, one := range held {
			inner, changed := s.value(one)
			key := s.Text(name)
			cleaned[key], found = inner, found || changed || key != name
		}
		return cleaned, found
	default:
		return value, false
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
	cleaned, found := s.value(decoded)
	if !found {
		return raw
	}
	written, _ := json.Marshal(cleaned)
	return written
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

// basicAuth is the key and the secret setting as HTTP basic auth sends them, base64 encoded.
func basicAuth(settings map[string]string) string {
	return base64.StdEncoding.EncodeToString([]byte(settings[settingKey] + ":" + settings[settingSecret]))
}
