package local_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/models"
	"github.com/baori-ai/baori/runtime/internal/models/local"
)

const sentinel = "sk-local-SENTINEL-0000"

// server is a local model on httptest that records each request's headers.
type server struct {
	mu      sync.Mutex
	headers []http.Header
	reply   string
}

func (s *server) start(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.headers = append(s.headers, r.Header.Clone())
		s.mu.Unlock()
		if r.URL.Path != chatPath {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(s.reply))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func request() models.Request {
	return models.Request{
		Model: asked, Prompt: "Classify.", Input: map[string]any{"a": 1},
		Schema: json.RawMessage(`{"type":"object"}`), MaxTokens: 64,
	}
}

const withUsage = `{"choices":[{"message":{"tool_calls":[{"function":` +
	`{"name":"answer","arguments":"{\"type\":\"x\"}"}}]}}],` +
	`"usage":{"prompt_tokens":40,"completion_tokens":5}}`

// Proves AC-29.
func TestAC29ANonLoopbackHostOrAnotherSchemeIsRefusedBeforeAnyRequest(t *testing.T) {
	for _, address := range []string{
		"http://10.0.0.5:11434", "http://models.example:11434", "ftp://127.0.0.1", "file:///tmp/x",
		"http://user:pw@127.0.0.1:1", "::not a url",
	} {
		if _, err := local.New(address, "", http.DefaultClient); err == nil {
			t.Errorf("%s was accepted", address)
		}
	}
	for _, address := range []string{"http://localhost:1", "https://127.0.0.1:1", "http://[::1]:1/"} {
		if _, err := local.New(address, "", http.DefaultClient); err != nil {
			t.Errorf("%s was refused: %v", address, err)
		}
	}
}

// Proves AC-29.
func TestAC29NoAuthorizationHeaderIsSentUnlessTheConnectionNamesAKey(t *testing.T) {
	s := &server{reply: withUsage}
	address := s.start(t)
	bare, _ := local.New(address, "", http.DefaultClient)
	keyed, _ := local.New(address, sentinel, http.DefaultClient)
	if answer := bare.Call(context.Background(), request()); answer.Outcome != models.OutcomeAnswered ||
		answer.TokensIn != 40 || answer.Estimate {
		t.Fatalf("answer %+v", answer)
	}
	keyed.Call(context.Background(), request())
	if s.headers[0].Get("Authorization") != "" || s.headers[1].Get("Authorization") != "Bearer "+sentinel {
		t.Fatalf("headers %v", s.headers)
	}
}

// Proves AC-30.
func TestAC30AServerWithNoUsageCountsTheMostInputPlusMaxOutputAsAnEstimate(t *testing.T) {
	s := &server{reply: strings.Replace(withUsage, `,"usage":{"prompt_tokens":40,"completion_tokens":5}`, "", 1)}
	client, _ := local.New(s.start(t), "", http.DefaultClient)
	answer := client.Call(context.Background(), request())
	if !answer.Estimate || answer.TokensIn != models.MostTokensIn(request()) || answer.TokensOut != 64 {
		t.Fatalf("answer %+v", answer)
	}
}

// Proves AC-28.
func TestAC28AnErrorFromTheLocalServerCarriesNoBodyAndNoKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom "+r.Header.Get("Authorization"), http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	client, _ := local.New(srv.URL, sentinel, http.DefaultClient)
	answer := client.Call(context.Background(), request())
	if answer.Outcome != models.OutcomeTransient || strings.Contains(answer.Reason, sentinel) ||
		strings.Contains(answer.Reason, "boom") {
		t.Fatalf("answer %+v", answer)
	}
}

// Proves AC-29.
func TestAC29ARefusedAddressIsNamedWithoutItsUserOrPassword(t *testing.T) {
	for _, address := range []string{"http://admin:s3cret-pw@10.0.0.5:11434", "http://admin:s3cret-pw@127.0.0.1:1"} {
		_, err := local.New(address, "", http.DefaultClient)
		if err == nil {
			t.Fatalf("%s was accepted", address)
		}
		if strings.Contains(err.Error(), "s3cret-pw") || strings.Contains(err.Error(), "admin") {
			t.Errorf("the refusal %q names the address's user or password", err)
		}
	}
}

// nothingAt is the sentence of an address where no connection can be opened.
func nothingAt(address string) string {
	return "Nothing answers at " + hostOf(address) + "; start the server or correct the address"
}

// unsure is the sentence of a 404 with no usable list.
func unsure(address string) string {
	return hostOf(address) + " does not have " + asked +
		", or LOCAL_MODEL_URL is not its plain address; check both, and leave /v1 off the address."
}

// closed is an address where a server was and nothing listens now.
func closed(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	return srv.URL
}

func TestAC68OnlyAConnectionThatCannotBeOpenedSaysThatNothingAnswers(t *testing.T) {
	away := closed(t)
	gone := called(t, away, time.Minute)
	if gone.Outcome != models.OutcomeTransient || gone.Reason != nothingAt(away) {
		t.Errorf("AC-68 with nothing there the call gave %+v", gone)
	}
	lost := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/half"+chatPath {
			w.Header().Set("Content-Length", "4096")
			_, _ = w.Write([]byte(`{"choices":`))
			return
		}
		if conn, _, err := http.NewResponseController(w).Hijack(); err == nil {
			if tcp, ok := conn.(*net.TCPConn); ok && r.URL.Path == "/reset"+chatPath {
				_ = tcp.SetLinger(0)
			}
			_ = conn.Close()
		}
	}))
	t.Cleanup(lost.Close)
	named := "the local model at " + hostOf(lost.URL)
	for _, how := range []string{"", "/reset"} {
		if answer := called(t, lost.URL+how, time.Minute); answer.Reason != "the connection to "+named+" failed" {
			t.Errorf("AC-68 a connection lost before an answer%s gave %q", how, answer.Reason)
		}
	}
	if answer := called(t, lost.URL+"/half", time.Minute); answer.Reason != "the answer from "+named+" was not JSON" {
		t.Errorf("AC-68 a connection lost during an answer gave %q", answer.Reason)
	}
}

func TestAC68ACallOutOfTimeOrCutOffKeepsItsWords(t *testing.T) {
	away := closed(t)
	if answer := called(t, away, 0); answer.Reason != "the call ran past its time limit" {
		t.Errorf("AC-68 a call out of time gave %q", answer.Reason)
	}
	client, _ := local.New(away, "", http.DefaultClient)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if answer := client.Call(ctx, request()); answer.Reason != "the call was cut off" {
		t.Errorf("AC-68 a cut-off call gave %q", answer.Reason)
	}
}

func TestAC69AC70AC72TheModelsAServerHasAreNamedCleanedAndLimited(t *testing.T) {
	const has, put = " does not have " + asked + "; it has: ", ". Put one of these in config/models.ts."
	long := strings.Repeat("x", 500)
	for name, c := range map[string]struct{ list, want string }{
		"AC-69 the names":     {`{"data":[{"id":"qwen3"},{"id":"gemma3:4b"}]}`, has + "qwen3, gemma3:4b" + put},
		"AC-69 more names":    {many(11), has + "m0, m1, m2, m3, m4, m5, m6, m7 and 3 more" + put},
		"AC-70 a long list":   {many(4000), has + "m0, m1, m2, m3, m4, m5, m6, m7 and 3992 more" + put},
		"AC-70 a long name":   {`{"data":[{"id":"` + long + `"}]}`, has + long[:64] + put},
		"AC-70 odd letters":   {`{"data":[{"id":"q\u001b[31m\r\nwen\u202e\u200f3\u0000"}]}`, has + "q[31mwen3" + put},
		"AC-70 a name of key": {`{"data":[{"id":"a-` + sentinel + `"},{"id":"qwen3"}]}`, has + "qwen3" + put},
		"AC-70 a hidden key": {
			`{"data":[{"id":"` + sentinel[:5] + `\u200b` + sentinel[5:] + `"},{"id":"qwen3"}]}`, has + "qwen3" + put,
		},
		"AC-72 an empty list": {
			`{"data":[]}`, " does not have " + asked + "; it has no models yet; add one to the server first.",
		},
		"AC-72 an empty list as null": {
			`{"data":null}`, " does not have " + asked + "; it has no models yet; add one to the server first.",
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := &shelf{status: http.StatusNotFound, list: listing(c.list)}
			address := s.start(t)
			if got := called(t, address, time.Minute); got.Reason != hostOf(address)+c.want || got.Output != nil {
				t.Errorf("got %+v, want %s", got, hostOf(address)+c.want)
			}
			if got, want := s.paths(), "POST "+chatPath+", GET "+listPath; got != want {
				t.Errorf("AC-70 a name was used for another call: %s", got)
			}
		})
	}
}

// many is a list of n models, m0 and on.
func many(n int) string {
	entries := make([]string, n)
	for i := range entries {
		entries[i] = fmt.Sprintf(`{"id":"m%d"}`, i)
	}
	return `{"data":[` + strings.Join(entries, ",") + `]}`
}

func TestAC72AListThatHoldsTheAskedModelKeepsTheSentenceOfA404(t *testing.T) {
	address := (&shelf{status: http.StatusNotFound, list: listing(`{"data":[{"id":"` + asked + `"}]}`)}).start(t)
	want := "the local model at " + hostOf(address) + " answered 404"
	if got := called(t, address, time.Minute).Reason; got != want {
		t.Errorf("AC-72 got %q, want %q", got, want)
	}
}

func TestAC71A404WithNoUsableListSaysToCheckTheModelAndTheAddress(t *testing.T) {
	good := `{"data":[{"id":"qwen3"}]}`
	elsewhere := httptest.NewServer(listing(good))
	t.Cleanup(elsewhere.Close)
	for name, list := range map[string]http.HandlerFunc{
		"a redirect": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, elsewhere.URL, http.StatusTemporaryRedirect)
		},
		"another status": func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(good))
		},
		"no JSON":             listing("<html>"),
		"no data field":       listing(`{"models":[{"id":"qwen3"}]}`),
		"an id of no text":    listing(`{"data":[{"id":"qwen3"},{"id":7}]}`),
		"an entry with no id": listing(`{"data":[{"id":"qwen3"},{}]}`),
		"past the byte limit": listing(good + strings.Repeat(" ", 1<<18)),
		"no list":             nil,
	} {
		t.Run(name, func(t *testing.T) {
			address := (&shelf{status: http.StatusNotFound, list: list}).start(t)
			if got := called(t, address, time.Minute); got.Outcome != models.OutcomeRefused || got.Reason != unsure(address) {
				t.Errorf("AC-71 got %+v, want %s", got, unsure(address))
			}
		})
	}
	mux := http.NewServeMux()
	mux.Handle(listPath, listing(good))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	if got := called(t, srv.URL+"/v1", time.Minute); got.Reason != unsure(srv.URL) {
		t.Errorf("AC-71 an address that ends in /v1 gave %q", got.Reason)
	}
}

func TestAC75NoSentenceHoldsTheServersTextOrTheKey(t *testing.T) {
	said := `"error":"` + planted + " " + sentinel + `"`
	for name, list := range map[string]string{
		"beside the names": `{"data":[{"id":"qwen3","owned_by":"` + planted + `"},{"id":"` + sentinel + `"}],` + said + `}`,
		"with no data":     `{` + said + `}`,
		"with no JSON":     planted + " " + sentinel,
		"with no models":   `{"data":[],` + said + `}`,
	} {
		for _, status := range []int{http.StatusNotFound, http.StatusInternalServerError, http.StatusBadRequest} {
			address := (&shelf{status: status, list: listing(list)}).start(t)
			for _, reason := range []string{called(t, address, time.Minute).Reason, embedded(t, address).Reason} {
				if reason == "" || strings.Contains(reason, planted) || strings.Contains(reason, sentinel) {
					t.Errorf("AC-75 %s, after %d, the sentence is %q", name, status, reason)
				}
			}
		}
	}
}
