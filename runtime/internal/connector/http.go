package connector

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/schema"
)

// ErrNotSource marks a live call on a package tool that is not one of its connection's two source read tools: the
// guard calls no other package or API description tool live, and reads no key for it.
var ErrNotSource = errors.New("only a source's two read tools are called live")

// ErrGone marks a resume marker the far side no longer knows, answered 410: the source starts again from the start.
var ErrGone = errors.New("the far side no longer knows the resume marker")

// ErrNotGiven marks a document the far side would not give, answered 400, 404 or 406, such as a folder or one
// deleted since it was listed: the source counts it as not read and goes on.
var ErrNotGiven = errors.New("the far side would not give the document")

// errRedirect marks a redirect the guard does not follow: to a host the connection does not declare, to an address
// that is not https, or one too many. It is final, so the call is never retried.
var errRedirect = errors.New("the far side redirected where the guard does not follow")

// The fields a read answer that is not JSON is given under.
const (
	FieldContent   = "content"
	FieldMediaType = "mediaType"
)

// The bounds of every live source call.
const (
	defaultTimeout = 30 * time.Second
	defaultRetries = 3
	longestWait    = time.Minute
	maxAnswer      = 1<<20 + 1
	maxRedirects   = 3
)

// Tally counts what live source calls did, as counts only.
type Tally struct {
	Calls    int `json:"calls"`
	Retries  int `json:"retries"`
	Waits    int `json:"rateLimitWaits"`
	Timeouts int `json:"timeouts"`
}

// Executor calls the changes, read and export tools of a connection's source live, from the compiled method and
// path, signed in as the connection declares, inside the connection's own hosts, and takes every secret out of what
// comes back. Every other connector package or API description tool is refused before any key is read.
type Executor struct {
	Source  Source
	Tools   *connections.Tools
	Doer    func(connection string) Doer
	Now     func() time.Time
	Sleep   func(ctx context.Context, wait time.Duration) error
	Timeout time.Duration
	Retries int

	mu      sync.Mutex
	signIns map[string]*SignIn
	tally   Tally
}

// Tally gives the counts of the calls made so far.
func (e *Executor) Tally() Tally {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.tally
}

func (e *Executor) count(change func(*Tally)) {
	e.mu.Lock()
	change(&e.tally)
	e.mu.Unlock()
}

// sourceTool finds a compiled tool and checks it is a read tool its connection's source names.
func (e *Executor) sourceTool(grant string) (connections.Tool, connections.Connection, error) {
	tool, found := e.Tools.Find(grant)
	_, short, _ := strings.Cut(grant, "/")
	if !found || e.Source.Table == nil {
		return tool, connections.Connection{}, fmt.Errorf("%w: tool %s is not among the compiled tools. Run baori "+
			"build again", ErrNotSource, grant)
	}
	connection := e.Source.Table.Connections[tool.Connection]
	ability := connection.Source
	if tool.Source != connections.SourcePackage || tool.Access != "read" || ability == nil || ability.Server == "" {
		return tool, connection, fmt.Errorf("%w: tool %s of connection %s is not a source read tool, so it was not "+
			"called and no key was read", ErrNotSource, grant, tool.Connection)
	}
	names := []string{ability.Changes.Tool, ability.Read.Tool}
	if ability.Read.Export != nil {
		names = append(names, ability.Read.Export.Tool)
	}
	if ability.Search != nil {
		names = append(names, ability.Search.Tool)
	}
	if !slices.Contains(names, short) {
		return tool, connection, fmt.Errorf("%w: tool %s of connection %s is not a source read tool, so it was not "+
			"called and no key was read", ErrNotSource, grant, tool.Connection)
	}
	return tool, connection, nil
}

func (e *Executor) signIn(name string) (*SignIn, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if held, ok := e.signIns[name]; ok {
		return held, nil
	}
	made, err := NewSignIn(e.Source, name, e.doer(name), e.Now)
	if err != nil {
		return nil, err
	}
	if e.signIns == nil {
		e.signIns = map[string]*SignIn{}
	}
	e.signIns[name] = made
	return made, nil
}

func (e *Executor) doer(name string) Doer {
	if e.Doer != nil {
		return e.Doer(name)
	}
	return &http.Client{
		Transport:     e.Source.network(name, 0),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// Call runs one source read tool once, retrying a rate-limited or unanswered call a bounded number of times, and
// gives its answer with every secret taken out. A JSON answer is checked against the pinned output schema; any other
// answer is given as its text and media type.
func (e *Executor) Call(ctx context.Context, grant string, input map[string]any) (any, error) {
	tool, connection, err := e.sourceTool(grant)
	if err != nil {
		return nil, err
	}
	input = withFixed(tool.Input, input)
	compiled, err := schema.Compile("", tool.Input)
	if err != nil || len(compiled.Validate(input)) > 0 {
		return nil, stated(fmt.Errorf("connection %s: tool %s was given an input its schema refuses", tool.Connection,
			grant))
	}
	signIn, err := e.signIn(tool.Connection)
	if err != nil {
		return nil, stated(err)
	}
	address, body, err := requestOf(connection.Source.Server, tool, input)
	if err != nil {
		return nil, stated(fmt.Errorf("connection %s: %w", tool.Connection, err))
	}
	answer, err := e.send(ctx, signIn, tool, connection, address, body)
	if err != nil {
		return nil, &sourceError{message: signIn.Secrets().Text(err.Error()), cause: kindOf(err)}
	}
	cleaned, _ := signIn.Secrets().value(answer)
	return cleaned, nil
}
