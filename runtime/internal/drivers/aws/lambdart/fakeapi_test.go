package lambdart_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambdart"
)

// The Runtime API's paths and headers, written out again here so the fake checks the wire, not the package's names.
const (
	nextPath  = "/2018-06-01/runtime/invocation/next"
	prefix    = "/2018-06-01/runtime/invocation/"
	requestID = "Lambda-Runtime-Aws-Request-Id"
	deadline  = "Lambda-Runtime-Deadline-Ms"
	mode      = "Lambda-Runtime-Function-Response-Mode"
	errType   = "Lambda-Runtime-Function-Error-Type"
	errBody   = "Lambda-Runtime-Function-Error-Body"
	nul8      = "\x00\x00\x00\x00\x00\x00\x00\x00"
	kindError = "error"
	kindReply = "response"
	// pieceBuffer and keptBuffer hold every piece and every answer a test sends before it reads them, so the fake never
	// blocks the bootstrap it is checking.
	pieceBuffer = 64
	keptBuffer  = 16
)

// queued is one invocation the fake hands out.
type queued struct {
	id       string
	deadline time.Time
	event    string
}

// answer is what the fake recorded for one request id; kind is kindReply or kindError.
type answer struct {
	kind        string
	streamed    bool
	contentType string
	raw         []byte
	errorType   string
	errorBody   string
	header      http.Header
}

// fakeAPI is a Runtime API that behaves as AWS documents it for every case the tests use, and refuses what Lambda
// refuses: an unknown request id, a second answer for one id, a streamed answer without the streaming mode header,
// with a Content-Length, without both trailers declared, with another content type, or whose prelude is not followed
// by eight NUL bytes. It records every answer and every refusal, and signals each piece of a stream as it arrives.
type fakeAPI struct {
	t       *testing.T
	mu      sync.Mutex
	queue   []queued
	handed  map[string]bool
	answers map[string]answer
	refused []string
	pieces  chan string
	kept    chan string
	server  *httptest.Server
}

func newFakeAPI(t *testing.T, invocations ...queued) *fakeAPI {
	t.Helper()
	f := &fakeAPI{
		t: t, queue: invocations, handed: map[string]bool{}, answers: map[string]answer{},
		pieces: make(chan string, pieceBuffer), kept: make(chan string, keptBuffer),
	}
	f.server = httptest.NewServer(f)
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeAPI) address() string { return strings.TrimPrefix(f.server.URL, "http://") }

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet && r.URL.Path == nextPath {
		f.next(w, r)
		return
	}
	id, kind, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, prefix), "/")
	if !ok || r.Method != http.MethodPost || (kind != kindReply && kind != kindError) {
		f.refuse(w, "a call to "+r.Method+" "+r.URL.Path)
		return
	}
	f.answer(w, r, id, kind)
}

// answer takes one answer or error for a request id the fake handed out, once.
func (f *fakeAPI) answer(w http.ResponseWriter, r *http.Request, id, kind string) {
	f.mu.Lock()
	known, done := f.handed[id], f.answers[id].kind != ""
	f.mu.Unlock()
	switch {
	case !known:
		f.refuse(w, "an answer for the unknown request id "+id)
	case done:
		f.refuse(w, "a second answer for request id "+id)
	case kind == kindReply && r.Header.Get(mode) == "streaming":
		f.streamed(w, r, id)
	default:
		body, _ := io.ReadAll(r.Body)
		f.keep(id, answer{
			kind: kind, contentType: r.Header.Get("Content-Type"), raw: body, errorType: r.Header.Get(errType),
			header: r.Header,
		})
		w.WriteHeader(http.StatusAccepted)
	}
}

func (f *fakeAPI) next(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	if len(f.queue) == 0 {
		f.mu.Unlock()
		<-r.Context().Done()
		return
	}
	one := f.queue[0]
	f.queue = f.queue[1:]
	f.handed[one.id] = true
	f.mu.Unlock()
	w.Header().Set(requestID, one.id)
	if !one.deadline.IsZero() {
		w.Header().Set(deadline, strconv.FormatInt(one.deadline.UnixMilli(), 10))
	}
	_, _ = io.WriteString(w, one.event)
}

func (f *fakeAPI) streamed(w http.ResponseWriter, r *http.Request, id string) {
	switch {
	case r.ContentLength != -1 || !slices.Contains(r.TransferEncoding, "chunked"):
		f.refuse(w, "a streamed answer that is not chunked")
		return
	case r.Header.Get("Content-Type") != lambdart.IntegrationType:
		f.refuse(w, "a streamed answer with the content type "+r.Header.Get("Content-Type"))
		return
	}
	if _, declared := r.Trailer[errType]; !declared {
		f.refuse(w, "a streamed answer that did not declare its error type trailer")
		return
	}
	if _, declared := r.Trailer[errBody]; !declared {
		f.refuse(w, "a streamed answer that did not declare its error body trailer")
		return
	}
	var raw bytes.Buffer
	piece := make([]byte, 64<<10)
	for {
		n, err := r.Body.Read(piece)
		if n > 0 {
			raw.Write(piece[:n])
			f.pieces <- string(piece[:n])
		}
		if err != nil {
			break
		}
	}
	if !separated(raw.String()) {
		f.refuse(w, "a streamed answer whose prelude is not followed by exactly eight NUL bytes")
		return
	}
	f.keep(id, answer{
		kind: kindReply, streamed: true, contentType: r.Header.Get("Content-Type"), raw: raw.Bytes(),
		errorType: r.Trailer.Get(errType), errorBody: r.Trailer.Get(errBody), header: r.Header,
	})
	w.WriteHeader(http.StatusAccepted)
}

func (f *fakeAPI) refuse(w http.ResponseWriter, what string) {
	f.mu.Lock()
	f.refused = append(f.refused, what)
	f.mu.Unlock()
	http.Error(w, "refused: "+what, http.StatusBadRequest)
}

func (f *fakeAPI) keep(id string, a answer) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers[id] = a
	f.kept <- id
}

// answered gives the one answer recorded for the id, failing the test on any refusal.
func (f *fakeAPI) answered(id string) answer {
	f.t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.refused) > 0 {
		f.t.Fatalf("the Runtime API refused %v", f.refused)
	}
	a, there := f.answers[id]
	if !there {
		f.t.Fatalf("no answer was recorded for %s", id)
	}
	return a
}

// streamedPrelude splits a streamed answer into its prelude and its body.
type streamedPrelude struct {
	StatusCode int               `json:"statusCode"`
	Headers    map[string]string `json:"headers"`
	Cookies    []string          `json:"cookies"`
}

func split(t *testing.T, a answer) (streamedPrelude, string) {
	t.Helper()
	head, body, found := strings.Cut(string(a.raw), nul8)
	if !found {
		t.Fatalf("the answer has no separator: %q", a.raw)
	}
	var p streamedPrelude
	if err := json.Unmarshal([]byte(head), &p); err != nil {
		t.Fatalf("the prelude %q is not JSON: %v", head, err)
	}
	return p, body
}

// separated says whether the prelude is followed by exactly eight NUL bytes.
func separated(raw string) bool {
	_, rest, found := strings.Cut(raw, "}"+nul8)
	return found && !strings.HasPrefix(rest, "\x00")
}
