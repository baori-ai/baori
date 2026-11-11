package client

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// slowServer answers every request in memory after a wait, so the fake clock of a synctest bubble decides the time.
type slowServer struct {
	wait  time.Duration
	calls int
}

func (s *slowServer) RoundTrip(request *http.Request) (*http.Response, error) {
	var message struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
	}
	data, _ := io.ReadAll(request.Body)
	_ = json.Unmarshal(data, &message)
	if message.Method == methodCall || message.Method == methodList {
		s.calls++
		select {
		case <-time.After(s.wait):
		case <-request.Context().Done():
			return nil, request.Context().Err()
		}
	}
	body := `{"tools":[]}`
	if message.Method == methodInitialize {
		body = `{"protocolVersion":"` + mcpVersion() + `"}`
	}
	header := http.Header{"Content-Type": []string{"application/json"}}
	text := `{"jsonrpc":"2.0","id":` + string(message.ID) + `,"result":` + body + `}`
	return &http.Response{StatusCode: http.StatusOK, Header: header, Body: io.NopCloser(strings.NewReader(text))}, nil
}

func slowClient(server *slowServer) *Client {
	return New(Options{Connection: tracker, URL: address, Transport: server})
}

func TestAc16AServerThatNeverAnswersEndsTheFetchAndTheCallAtTheLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server := &slowServer{wait: time.Hour}
		began := time.Now()
		_, listErr := slowClient(server).List(context.Background())
		_, callErr := slowClient(server).Call(context.Background(), "create_issue", nil)
		for _, err := range []error{listErr, callErr} {
			if !errors.Is(err, ErrTimeout) || errors.Is(err, ErrNotSent) {
				t.Fatalf("got %v, want ErrTimeout after the request left", err)
			}
			if !strings.Contains(err.Error(), "connection tracker") || !strings.Contains(err.Error(), "the limit is 30s") {
				t.Errorf("got %q, want the connection and the limit named", err)
			}
		}
		if waited := time.Since(began); waited < 2*Limit || waited > 2*Limit+time.Second {
			t.Errorf("waited %s, want the 30 second limit twice", waited)
		}
		if server.calls != 2 {
			t.Errorf("the server saw %d requests, want each sent once", server.calls)
		}
	})
}

func TestAnAnswerAtTheLimitIsTakenAndOneOverItIsNot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		if _, err := slowClient(&slowServer{wait: Limit}).List(context.Background()); err != nil {
			t.Errorf("got %v for an answer at 30 seconds, want it taken", err)
		}
		_, err := slowClient(&slowServer{wait: Limit + time.Millisecond}).List(context.Background())
		if !errors.Is(err, ErrTimeout) {
			t.Errorf("got %v for an answer over 30 seconds, want ErrTimeout", err)
		}
	})
}

func TestATimeoutBeforeTheCallLeavesSaysItWasNotSent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stuck := roundTrip(func(request *http.Request) (*http.Response, error) {
			<-request.Context().Done()
			return nil, request.Context().Err()
		})
		client := New(Options{Connection: tracker, URL: address, Transport: stuck})
		_, err := client.Call(context.Background(), "create_issue", nil)
		if !errors.Is(err, ErrTimeout) || !errors.Is(err, ErrNotSent) {
			t.Errorf("got %v, want a timeout that says the call was not sent", err)
		}
	})
}

type roundTrip func(*http.Request) (*http.Response, error)

func (r roundTrip) RoundTrip(request *http.Request) (*http.Response, error) { return r(request) }

const (
	stream = "text/event-stream"
	plain  = "application/json"
)

// sized is a client whose server answers a tool call with exactly size bytes, as plain JSON or as one event.
func sized(size int, media string) *Client {
	opening, closing := `{"jsonrpc":"2.0","id":2,"result":{"content":"`, `"}}`
	if media == stream {
		opening, closing = "data: "+opening, closing+"\n\n"
	}
	answer := opening + strings.Repeat("a", size-len(opening)-len(closing)) + closing
	hello := `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"` + mcpVersion() + `"}}`
	respond := func(media, text string) (*http.Response, error) {
		header := http.Header{"Content-Type": []string{media}}
		return &http.Response{StatusCode: http.StatusOK, Header: header, Body: io.NopCloser(strings.NewReader(text))}, nil
	}
	return New(Options{Connection: tracker, URL: address, Transport: roundTrip(
		func(request *http.Request) (*http.Response, error) {
			data, _ := io.ReadAll(request.Body)
			if strings.Contains(string(data), methodCall) {
				return respond(media, answer)
			}
			return respond(plain, hello)
		})})
}

func TestAc33AnAnswerAtOneMebibyteIsTakenAndOneOverItIsRefused(t *testing.T) {
	for _, media := range []string{plain, stream} {
		if _, err := sized(MaxBody, media).Call(context.Background(), "big", nil); err != nil {
			t.Errorf("%s: got %v for an answer of exactly 1 MiB, want it taken", media, err)
		}
		_, err := sized(MaxBody+1, media).Call(context.Background(), "big", nil)
		if !errors.Is(err, ErrTooLarge) {
			t.Fatalf("%s: got %v for an answer one byte over 1 MiB, want ErrTooLarge", media, err)
		}
		if len(err.Error()) > 200 {
			t.Errorf("%s: the refusal echoes the answer body", media)
		}
	}
}
