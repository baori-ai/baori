// Package connections holds the project's connections, read from .baori/connections.json: each connection's driver,
// the names of the env keys it needs and, for http, the only hosts it may reach. The file never holds a secret value.
package connections

import "slices"

// Format is the connections format version this guard reads.
const Format = 1

// DriverHTTP is the driver whose connections reach hosts.
const DriverHTTP = "http"

// DriverMCP is the driver of a connection to an MCP server, whose tools the guard itself calls.
const DriverMCP = "mcp"

// EnvKey is one setting read from the environment, by key name only.
type EnvKey struct {
	Setting  string `json:"setting"`
	Key      string `json:"key"`
	Fallback bool   `json:"fallback"`
}

// Connection is one named, configured instance of a driver.
type Connection struct {
	Driver   string         `json:"driver"`
	Settings map[string]any `json:"settings"`
	Env      []EnvKey       `json:"env"`
	Hosts    []string       `json:"hosts,omitempty"`
	Signing  *Signing       `json:"signing,omitempty"`
}

// Signing is how what a connection's far side sends is verified, by name only: the scheme and the env key of the
// signing secret, never its value.
type Signing struct {
	Scheme string `json:"scheme"`
	Secret string `json:"secret"`
}

// Table is every connection of the project. The empty table knows no connection, so it reaches nothing.
type Table struct {
	Format      int                   `json:"format"`
	Connections map[string]Connection `json:"connections"`
}

// Known says whether the project declares a connection.
func (t *Table) Known(name string) bool {
	_, ok := t.Connections[name]
	return ok
}

// Driver is the driver of a connection, empty for an unknown one.
func (t *Table) Driver(name string) string {
	return t.Connections[name].Driver
}

// Hosts lists the only hosts a connection may reach. An unknown connection, or one with no hosts, reaches nothing.
func (t *Table) Hosts(name string) []string {
	return slices.Clone(t.Connections[name].Hosts)
}

// Allows says whether a connection may reach a host: by exact name among its own compiled hosts, with no wildcard and
// no list shared between connections.
func (t *Table) Allows(name, host string) bool {
	return slices.Contains(t.Connections[name].Hosts, host)
}
