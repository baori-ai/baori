package connector

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strconv"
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

// kindOfStatus is the kind of failure an answer a source tells apart stands for, or nil.
func kindOfStatus(status int) error {
	switch status {
	case http.StatusGone:
		return ErrGone
	case http.StatusBadRequest, http.StatusNotFound, http.StatusNotAcceptable:
		return ErrNotGiven
	}
	return nil
}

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
		Transport:     e.Source.Table.Transport(name, direct()),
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

// withFixed adds each input field whose schema holds one const value, such as alt=media on a download, so a package
// can name a fixed query the source ability does not give.
func withFixed(input json.RawMessage, given map[string]any) map[string]any {
	var described struct {
		Properties map[string]map[string]any `json:"properties"`
	}
	_ = json.Unmarshal(input, &described)
	filled := map[string]any{}
	for name, property := range described.Properties {
		if fixed, ok := property["const"]; ok {
			filled[name] = fixed
		}
	}
	for name, value := range given {
		filled[name] = value
	}
	return filled
}

// sourceError is a failed source call in a sentence that holds no secret, still telling its kind apart.
type sourceError struct {
	message string
	cause   error
}

func (e *sourceError) Error() string { return e.message }

func (e *sourceError) Unwrap() error { return e.cause }

// requestOf fills the path's {fields} from the input and sends the rest as the query of a GET or the JSON body of a
// POST that only queries.
func requestOf(server string, tool connections.Tool, input map[string]any) (string, []byte, error) {
	path, rest := tool.Path, map[string]any{}
	for name, value := range input {
		placeholder := "{" + name + "}"
		if strings.Contains(path, placeholder) {
			path = strings.ReplaceAll(path, placeholder, url.PathEscape(fmt.Sprint(value)))
			continue
		}
		rest[name] = value
	}
	if strings.Contains(path, "{") {
		return "", nil, errors.New("the path of the tool needs a field the input does not give")
	}
	address := strings.TrimSuffix(server, "/") + path
	if tool.Method != http.MethodGet {
		body, err := json.Marshal(rest)
		return address, body, err
	}
	query := url.Values{}
	for name, value := range rest {
		query.Set(name, fmt.Sprint(value))
	}
	if len(query) > 0 {
		address += "?" + query.Encode()
	}
	return address, nil, nil
}

func (e *Executor) retries() int {
	if e.Retries > 0 {
		return e.Retries
	}
	return defaultRetries
}

func (e *Executor) wait(ctx context.Context, wait time.Duration) error {
	if e.Sleep != nil {
		return e.Sleep(ctx, wait)
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (e *Executor) send(
	ctx context.Context, signIn *SignIn, tool connections.Tool, connection connections.Connection, address string,
	body []byte,
) (any, error) {
	for attempt := 0; ; attempt++ {
		e.count(func(t *Tally) { t.Calls++ })
		answer, retryAfter, err := e.once(ctx, signIn, tool, connection, address, body)
		if retryAfter < 0 || attempt >= e.retries() {
			return answer, err
		}
		e.count(func(t *Tally) { t.Retries++ })
		if err := e.wait(ctx, retryAfter); err != nil {
			return nil, stated(fmt.Errorf("connection %s: the call was stopped while waiting to retry", tool.Connection))
		}
	}
}

// once sends one attempt and says how long to wait before the next one, or -1 when the attempt is final.
func (e *Executor) once(
	ctx context.Context, signIn *SignIn, tool connections.Tool, connection connections.Connection, address string,
	body []byte,
) (any, time.Duration, error) {
	timeout := e.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	bounded, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	header, value, err := signIn.Header(bounded)
	if err != nil {
		return nil, -1, err
	}
	request, err := http.NewRequestWithContext(bounded, tool.Method, address, bytes.NewReader(body))
	if err != nil {
		return nil, -1, fmt.Errorf("connection %s: the request cannot be made", tool.Connection)
	}
	for name, fixed := range connection.Headers {
		request.Header.Set(name, fixed)
	}
	request.Header.Set(header, value)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := e.follow(bounded, tool.Connection, request)
	if errors.Is(err, errRedirect) {
		return nil, -1, fmt.Errorf("connection %s: %w", tool.Connection, err)
	}
	if err != nil {
		if bounded.Err() != nil && ctx.Err() == nil {
			e.count(func(t *Tally) { t.Timeouts++ })
			return nil, time.Second, fmt.Errorf("connection %s: the call took longer than %s", tool.Connection, timeout)
		}
		return nil, time.Second, fmt.Errorf("connection %s: the call did not answer: %w", tool.Connection, err)
	}
	defer func() { _ = response.Body.Close() }()
	return e.answerOf(tool, response)
}

// follow sends a request and follows a redirect to another of the connection's hosts as a plain GET with no
// credential header, so a download address never receives the token.
func (e *Executor) follow(ctx context.Context, connection string, request *http.Request) (*http.Response, error) {
	doer := e.doer(connection)
	for range maxRedirects {
		response, err := doer.Do(request)
		if err != nil || response.StatusCode < 300 || response.StatusCode > 399 {
			return response, err
		}
		_ = response.Body.Close()
		next, err := request.URL.Parse(response.Header.Get("Location"))
		if err != nil || next.Scheme != "https" {
			return nil, fmt.Errorf("%w: the address is not https", errRedirect)
		}
		if err := e.Source.Table.Reach(connection, next.Hostname()); err != nil {
			return nil, fmt.Errorf("%w: %w", errRedirect, err)
		}
		request, err = http.NewRequestWithContext(ctx, http.MethodGet, next.String(), http.NoBody)
		if err != nil {
			return nil, err
		}
	}
	return nil, fmt.Errorf("%w: it redirected too many times", errRedirect)
}

func (e *Executor) answerOf(tool connections.Tool, response *http.Response) (any, time.Duration, error) {
	data, _ := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
	if wait, err := e.refusal(tool.Connection, response); err != nil {
		return nil, wait, err
	}
	media, _, _ := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if media != "application/json" {
		return map[string]any{FieldContent: string(data), FieldMediaType: response.Header.Get("Content-Type")}, -1, nil
	}
	var output any
	if err := json.Unmarshal(data, &output); err != nil {
		return nil, -1, fmt.Errorf("connection %s: %w: it cannot be read", tool.Connection, ErrAnswer)
	}
	if err := checkOutput(tool, output); err != nil {
		return nil, -1, fmt.Errorf("connection %s: %w", tool.Connection, err)
	}
	return output, -1, nil
}

// refusal reads an answer that is not a success: how long to wait before a retry, or -1 when it is final, and the
// failure with its kind.
func (e *Executor) refusal(connection string, response *http.Response) (time.Duration, error) {
	switch status := response.StatusCode; {
	case status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable:
		e.count(func(t *Tally) { t.Waits++ })
		return retryAfter(response.Header.Get("Retry-After"), e.now()), stated(fmt.Errorf(
			"connection %s: the far side answered %d, rate limited, more times than the guard retries",
			connection, status))
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return -1, stated(fmt.Errorf("%w: connection %s in .baori/connections.json was refused (%d). Sign in "+
			"again or check its credentials", ErrSignIn, connection, status))
	case status < 200 || status > 299:
		kind := kindOfStatus(status)
		if kind == nil {
			return -1, stated(fmt.Errorf("connection %s: the far side answered %d", connection, status))
		}
		return -1, stated(fmt.Errorf("%w: connection %s answered %d", kind, connection, status))
	}
	return -1, nil
}

func (e *Executor) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

// retryAfter reads a Retry-After of seconds or a date, never longer than a minute, and a second when it says nothing.
func retryAfter(value string, now time.Time) time.Duration {
	wait := time.Second
	if seconds, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && seconds >= 0 {
		wait = time.Duration(seconds) * time.Second
	} else if at, err := http.ParseTime(value); err == nil {
		wait = at.Sub(now)
	}
	return min(max(wait, 0), longestWait)
}
