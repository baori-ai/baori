package subjects_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	knowledgefake "github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/fake"
	mwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
	"github.com/baori-ai/baori/runtime/internal/store"
	storememory "github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

var errDown = errors.New("the store is down")

type unlisted struct{ *fake.Driver }

func (unlisted) ListSubject(context.Context, mwire.Subject) ([]mwire.Record, error) {
	return nil, errDown
}

type unmarked struct{ *fake.Driver }

func (unmarked) Get(context.Context, mwire.Key) (mwire.Record, bool, error) {
	return mwire.Record{}, false, errDown
}

type unerased struct{ *fake.Driver }

func (unerased) DeleteSubject(context.Context, mwire.Subject) (int, error) {
	return 0, errDown
}

type untagged struct{ *storememory.Store }

func (untagged) RunsAbout(string) ([]store.Run, error) {
	return nil, errDown
}

type uncleared struct{ *storememory.Store }

func (uncleared) EraseContent(string) error {
	return errDown
}

type undeleted struct{ *knowledgefake.Driver }

func (undeleted) DeleteSubject(context.Context, string, string, string) (int, error) {
	return 0, errDown
}

func ask(t *testing.T, service *subjects.Service, action, body string) int {
	t.Helper()
	mux := http.NewServeMux()
	full := func(*http.Request) (string, bool) { return "key:ops", true }
	mux.Handle("POST /api/subjects/{action}", subjects.Handler(service, full))
	answer := httptest.NewRecorder()
	asked := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/subjects/"+action,
		bytes.NewBufferString(body))
	mux.ServeHTTP(answer, asked)
	return answer.Code
}

func TestMemoryRule13TheSubjectRoutesAnswerEachRefusalWithItsStatus(t *testing.T) {
	k := keptAbout(t)
	asked := `{"kind":"customer","id":"c-42"}`
	for _, c := range []struct {
		action, body string
		want         int
	}{
		{"show", "not json", http.StatusBadRequest},
		{"forget", asked, http.StatusNotFound},
		{"show", `{"kind":"customer"}`, http.StatusBadRequest},
		{"erase", asked, http.StatusOK},
	} {
		if got := ask(t, k.service, c.action, c.body); got != c.want {
			t.Fatalf("%s %s: %d, want %d", c.action, c.body, got, c.want)
		}
	}
	k.service.Memory.Key = nil
	if got := ask(t, k.service, "erase", asked); got != http.StatusConflict {
		t.Fatalf("no key: %d", got)
	}
}

func TestMemoryRule13AStoreThatDoesNotAnswerFailsShowAndErase(t *testing.T) {
	k := keptAbout(t)
	k.service.Memory.Driver = unlisted{fake.New()}
	if got := ask(t, k.service, "show", `{"kind":"customer","id":"c-42"}`); got != http.StatusInternalServerError {
		t.Fatalf("show: %d", got)
	}
	if _, err := k.service.Erase(context.Background(), subjects.Asked{Kind: customer, ID: c42}); !errors.Is(err, errDown) {
		t.Fatalf("erase: %v", err)
	}
	k = keptAbout(t)
	k.service.Knowledge.Driver = undeleted{knowledgefake.New()}
	k.service.Now = nil
	if _, err := k.service.Erase(context.Background(), subjects.Asked{Kind: customer, ID: c42}); !errors.Is(err, errDown) {
		t.Fatalf("erase: %v", err)
	}
	k = keptAbout(t)
	k.service.Now = nil
	if _, err := k.service.Erase(context.Background(), subjects.Asked{Kind: customer, ID: c42}); err != nil {
		t.Fatal(err)
	}
}

func TestMemoryRule13EveryPlaceASubjectIsKeptFailsShowOrEraseWhenItDoesNotAnswer(t *testing.T) {
	asked := subjects.Asked{Kind: customer, ID: c42}
	for name, broken := range map[string]func(k kept){
		"marker": func(k kept) { k.service.Memory.Driver = unmarked{fake.New()} },
		"runs":   func(k kept) { k.service.Store = untagged{k.runs} },
		"sealed": func(k kept) { k.service.Memory.Sealer = otherSealer(t) },
	} {
		k := keptAbout(t)
		broken(k)
		if _, err := k.service.Show(context.Background(), asked); err == nil {
			t.Fatalf("%s: show passed", name)
		}
	}
	for name, broken := range map[string]func(k kept){
		"delete":  func(k kept) { k.service.Memory.Driver = unerased{fake.New()} },
		"runs":    func(k kept) { k.service.Store = untagged{k.runs} },
		"content": func(k kept) { k.service.Store = uncleared{k.runs} },
		"sealed":  func(k kept) { k.service.Memory.Sealer = otherSealer(t) },
	} {
		k := keptAbout(t)
		broken(k)
		if _, err := k.service.Erase(context.Background(), asked); err == nil {
			t.Fatalf("%s: erase passed", name)
		}
	}
}

func otherSealer(t *testing.T) *memory.Sealer {
	t.Helper()
	key, err := memory.SessionKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sealer, err := memory.NewSealer(key, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return sealer
}
