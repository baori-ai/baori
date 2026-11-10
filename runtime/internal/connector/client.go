// Package connector reaches the far side of a connection for the guard. For an mcp connection it builds the outbound
// MCP client from the compiled connections file and the guard's own environment: the address and the plain headers
// from the file, the token and the secret headers from the environment by key name, and the connection's own egress,
// so the key leaves only for a host the connection may reach. Nothing here writes a key to a log, an event or an error.
package connector

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/mcp/client"
)

// ErrUnknown marks a connection the connections file does not hold as an mcp connection.
var ErrUnknown = errors.New("the connection is not an mcp connection")

// ErrNoKey marks a connection whose key or token is not set in the guard's environment.
var ErrNoKey = errors.New("the key is not set")

const (
	settingURL     = "url"
	settingToken   = "token"
	settingHeaders = "headers"
	headerPrefix   = settingHeaders + "."
)

// Source is what a client is built from: the compiled connections, the guard's environment and where to log.
type Source struct {
	Table  *connections.Table
	Env    func(string) string
	Logger *slog.Logger
}

// direct reaches the host it is given and nothing else: no proxy is read from the environment.
func direct() http.RoundTripper {
	transport, _ := http.DefaultTransport.(*http.Transport)
	plain := transport.Clone()
	plain.Proxy = nil
	return plain
}

func plainHeaders(connection connections.Connection) map[string]string {
	headers := map[string]string{}
	stated, _ := connection.Settings[settingHeaders].(map[string]any)
	for name, value := range stated {
		if text, ok := value.(string); ok {
			headers[name] = text
		}
	}
	return headers
}

// NewClient builds the MCP client of one connection. A key the connection reads and the environment does not hold
// is named, by its name only.
func NewClient(source Source, name string) (*client.Client, error) {
	if source.Table == nil || source.Table.Driver(name) != connections.DriverMCP {
		return nil, fmt.Errorf("%w: %s. Name a connection with driver mcp from config/connections.ts and "+
			"run baori build", ErrUnknown, name)
	}
	connection := source.Table.Connections[name]
	address, _ := connection.Settings[settingURL].(string)
	options := client.Options{
		Connection: name, URL: address, Headers: plainHeaders(connection), Logger: source.Logger,
		Transport: source.Table.Transport(name, direct()),
	}
	for _, read := range connection.Env {
		value := source.Env(read.Key)
		if value == "" {
			return nil, fmt.Errorf("%w: connection %s needs %s. Set it in .env or the environment",
				ErrNoKey, name, read.Key)
		}
		if read.Setting == settingToken {
			options.Token = value
		}
		if header, found := strings.CutPrefix(read.Setting, headerPrefix); found {
			options.Headers[header] = value
		}
	}
	return client.New(options), nil
}
