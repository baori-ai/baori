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
	Driver   string            `json:"driver"`
	Settings map[string]any    `json:"settings"`
	Env      []EnvKey          `json:"env"`
	Hosts    []string          `json:"hosts,omitempty"`
	Signing  *Signing          `json:"signing,omitempty"`
	SignIn   *SignIn           `json:"signIn,omitempty"`
	EndUser  bool              `json:"endUser,omitempty"`
	Source   *Source           `json:"source,omitempty"`
	Headers  map[string]string `json:"headers,omitempty"`
	Server   string            `json:"server,omitempty"`
	Live     *Live             `json:"live,omitempty"`
	Mail     *Mail             `json:"mail,omitempty"`
	Postgres *Postgres         `json:"postgres,omitempty"`
	MySQL    *MySQL            `json:"mysql,omitempty"`
}

// MySQL is the one database a mysql connection reaches: the host and port its dsn must name. The dsn, with its
// password, is read through env() only.
type MySQL = Postgres

// Postgres is the one database a postgres connection with statements reaches: the host and port its url must name.
// The url, with its password, is read through env() only.
type Postgres struct {
	Host string `json:"host"`
	Port int    `json:"port"`
}

// Mail is a mail package connection's endpoints: the SMTP server it sends through, the IMAP server it reads and the
// one fixed From address. The username and password are read through env() only.
type Mail struct {
	SMTP Endpoint `json:"smtp"`
	IMAP Endpoint `json:"imap"`
	From string   `json:"from"`
	// Provider names the hosted per-person sign-in the connection uses, such as gmail or microsoft365; empty, the
	// username and password are read through env().
	Provider string `json:"provider,omitempty"`
}

// Endpoint is one mail server: its host, its port and how TLS starts on it.
type Endpoint struct {
	Host string `json:"host"`
	Port int    `json:"port"`
	TLS  string `json:"tls"`
}

// The ways TLS starts on a mail endpoint: at once, or by a STARTTLS upgrade that must complete.
const (
	TLSImplicit = "implicit"
	TLSStartTLS = "starttls"
)

// Live is a connection's declared live call policy, every key optional.
type Live struct {
	Timeout           string `json:"timeout,omitempty"`
	Retries           *int   `json:"retries,omitempty"`
	MaxAnswer         int64  `json:"maxAnswer,omitempty"`
	Ports             []int  `json:"ports,omitempty"`
	IdempotencyHeader string `json:"idempotencyHeader,omitempty"`
}

// The ways a connector package connection signs in, as its package declares.
const (
	SignInKey               = "key"
	SignInPerson            = "person"
	SignInClientCredentials = "client-credentials"
)

// SignIn is how the guard signs a connector package connection's live calls in: the key as it is, or with the secret
// setting as basic auth when Basic is set, or as AWS Signature Version 4 for the service SigV4 names, or in the
// address when Path is set, a person's refresh token renewed at the token address, or client credentials asked at the
// token address. Names and addresses only.
type SignIn struct {
	Kind      string   `json:"kind"`
	Header    string   `json:"header,omitempty"`
	Prefix    string   `json:"prefix,omitempty"`
	Basic     bool     `json:"basic,omitempty"`
	Path      bool     `json:"path,omitempty"`
	SigV4     string   `json:"sigv4,omitempty"`
	Authorize string   `json:"authorize,omitempty"`
	Token     string   `json:"token,omitempty"`
	Scopes    []string `json:"scopes,omitempty"`
	Scope     string   `json:"scope,omitempty"`
	Picker    bool     `json:"picker,omitempty"`
	Revoke    string   `json:"revoke,omitempty"`
	Query     string   `json:"query,omitempty"`
	Expires   int      `json:"expires,omitempty"`
	// RevokeMethod is DELETE when the revoke address revokes the access token the call carries; otherwise the
	// refresh token is posted as a form.
	RevokeMethod string `json:"revokeMethod,omitempty"`
	// TokenScope sends the declared scopes on the code exchange and every renewal, for a vendor that needs them.
	TokenScope bool `json:"tokenScope,omitempty"`
	// RotatesRefresh marks a vendor that replaces the refresh token on every renewal, so a renewal whose answer is
	// lost may have spent it.
	RotatesRefresh bool `json:"rotatesRefresh,omitempty"`
	// RevokeAuth is client-basic when a DELETE revoke carries the client id and secret as basic auth and the access
	// token in a JSON body, with {client_id} in the address the client id.
	RevokeAuth string `json:"revokeAuth,omitempty"`
	// GrantedScope is comma when the token answer lists the granted scopes comma-separated.
	GrantedScope string `json:"grantedScope,omitempty"`
}

// RevokeDelete is the revoke method of a vendor that revokes the access token a DELETE carries.
const RevokeDelete = "DELETE"

// RevokeClientBasic is the revoke auth of a vendor whose DELETE revoke takes the client's basic auth.
const RevokeClientBasic = "client-basic"

// ScopeComma is the granted scope reading of a vendor that lists the granted scopes comma-separated.
const ScopeComma = "comma"

// ScopeEntra is the granted scope reading of the Microsoft identity platform: any case, possibly URL-encoded, with or
// without the resource address, and the OpenID Connect scopes granted with any delegated permission left out.
const ScopeEntra = "entra"

// Source is the source ability of a connection's package: the read tool listing changes since a resume marker and
// the read tool reading one document, with the fields each uses.
type Source struct {
	Changes SourceChanges `json:"changes"`
	Read    SourceRead    `json:"read"`
	Search  *SourceSearch `json:"search,omitempty"`
	Server  string        `json:"server,omitempty"`
}

// SourceSearch names the source's own search tool: the input field taking the question, the answer field holding the
// matching documents, the field of each holding the id the read tool takes, the input field taking the place, and
// the query language template the question is put in.
type SourceSearch struct {
	Tool     string `json:"tool"`
	Query    string `json:"query"`
	Items    string `json:"items"`
	ID       string `json:"id"`
	Location string `json:"location,omitempty"`
	Template string `json:"template,omitempty"`
}

// SourceChanges names the changes tool and its fields.
type SourceChanges struct {
	Tool     string `json:"tool"`
	Marker   string `json:"marker"`
	Next     string `json:"next"`
	Items    string `json:"items"`
	ID       string `json:"id"`
	Deleted  string `json:"deleted"`
	Name     string `json:"name,omitempty"`
	Media    string `json:"media,omitempty"`
	Done     string `json:"done,omitempty"`
	Location string `json:"location,omitempty"`
	Full     bool   `json:"full,omitempty"`
}

// SourceRead names the read tool and its fields.
type SourceRead struct {
	Tool     string        `json:"tool"`
	ID       string        `json:"id"`
	Body     string        `json:"body,omitempty"`
	Media    string        `json:"media,omitempty"`
	Location string        `json:"location,omitempty"`
	Export   *SourceExport `json:"export,omitempty"`
	Pages    *SourcePages  `json:"pages,omitempty"`
}

// SourcePages pages and nests a read tool's answer for a far side that gives a document as a list of blocks: the
// input field a cursor is sent in, the answer field holding the next one, the block field that says a block has
// children, and the bounds of list calls per document and levels of blocks read.
type SourcePages struct {
	Cursor   string `json:"cursor"`
	Next     string `json:"next"`
	Children string `json:"children"`
	Calls    int    `json:"calls"`
	Depth    int    `json:"depth"`
}

// SourceExport names the read tool that exports a document kept in the far side's own format as a type sync reads.
type SourceExport struct {
	Tool string `json:"tool"`
	ID   string `json:"id"`
	Type string `json:"type"`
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
