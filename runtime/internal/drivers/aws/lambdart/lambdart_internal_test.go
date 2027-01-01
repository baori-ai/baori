package lambdart

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A Runtime API address that cannot make a URL fails every call before anything is sent.
func TestAnAddressThatMakesNoURLFailsEveryCall(t *testing.T) {
	l := Loop{API: "bad host\x7f"}
	if _, err := l.next(t.Context()); err == nil {
		t.Fatal("asking for the next invocation at a broken address gave no error")
	}
	if err := l.post(t.Context(), "id", "/response", jsonType, nil, nil); err == nil {
		t.Fatal("answering at a broken address gave no error")
	}
	empty := &http.Response{Body: io.NopCloser(strings.NewReader(""))}
	if err := l.send(t.Context(), t.Context(), "id", empty); err == nil {
		t.Fatal("streaming to a broken address gave no error")
	}
}

func TestAnInvocationWhoseBodyIsCutShortIsAnError(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(headerRequestID, "short")
		w.Header().Set("Content-Length", "100")
		_, _ = io.WriteString(w, "{")
	}))
	t.Cleanup(api.Close)
	if _, err := (Loop{API: strings.TrimPrefix(api.URL, "http://")}).next(t.Context()); err == nil {
		t.Fatal("an invocation cut short gave no error")
	}
}

func TestAStreamedAnswerTheRuntimeAPICannotTakeIsAnError(t *testing.T) {
	l := Loop{API: "127.0.0.1:1"}
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, l.url("x/response"), strings.NewReader(""))
	if err := l.answered(req); err == nil {
		t.Fatal("an answer nobody took gave no error")
	}
}

// failingWriter stands in for a Runtime API that stopped reading the stream.
type failingWriter struct{ after int }

func (w *failingWriter) Write(p []byte) (int, error) {
	if w.after <= 0 {
		return 0, errors.New("the Runtime API stopped reading")
	}
	w.after--
	return len(p), nil
}

func TestAStreamTheRuntimeAPIStopsReadingEndsAsBroken(t *testing.T) {
	for name, after := range map[string]int{"before the prelude": 0, "after the prelude": 1} {
		t.Run(name, func(t *testing.T) {
			resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("x"))}
			if got := (Loop{}).copyAnswer(t.Context(), &failingWriter{after: after}, resp); got != errStreamBroken {
				t.Fatalf("a stream nobody read ended with %v", got)
			}
		})
	}
}

func TestTheDefaultsAreTheSystemClockTheDefaultMarginAndTheGivenClient(t *testing.T) {
	client := &http.Client{Timeout: time.Minute}
	l := Loop{Client: client}
	if l.client().Timeout != client.Timeout || client.CheckRedirect != nil ||
		l.margin() != DefaultMargin || l.maxStream() != DefaultMaxStream ||
		time.Since(l.now()) > time.Minute {
		t.Fatal("the defaults are not the documented ones")
	}
	bounded, cancel := l.bounded(context.Background(), invoked{deadline: time.Now().Add(time.Hour)})
	defer cancel()
	if until, ok := bounded.Deadline(); !ok || time.Until(until) > time.Hour-DefaultMargin {
		t.Fatalf("the guard is read until %v", until)
	}
}
