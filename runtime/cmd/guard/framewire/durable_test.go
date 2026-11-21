package framewire

import (
	"context"
	"encoding/base64"
	"html"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/callers/stepup"
	"github.com/baori-ai/baori/runtime/internal/mailconfirm"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

func openedStore(t *testing.T) *embedded.Store {
	t.Helper()
	opened, err := embedded.Open(context.Background(), filepath.Join(t.TempDir(), "baori.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = opened.Close() })
	return opened
}

// @obligation AC-27
func TestStepUpGateKeepsChallengesInTheRunDatabase(t *testing.T) {
	opened := openedStore(t)
	challenges, spent := Shared(opened)
	if challenges == nil || spent == nil {
		t.Fatal("a durable store gave no shared gate stores")
	}
	if c, s := Shared(memory.New()); c != nil || s != nil {
		t.Fatal("a store in memory gave shared gate stores")
	}
	signIn, err := NewSignIn(SignInInputs{
		Env: settings{}.env, Now: at, Logger: slog.New(slog.DiscardHandler), Challenges: challenges,
	})
	if err != nil {
		t.Fatal(err)
	}
	action := stepup.Action{Kind: stepup.KindSecret, Target: "STRIPE_KEY", BodyHash: stepup.BodyHash([]byte(`{}`))}
	made, err := signIn.Gate.Challenge(context.Background(), "egret#sara", action)
	if err != nil {
		t.Fatal(err)
	}
	kept, err := opened.Challenges().Challenge(context.Background(), made.ID)
	if err != nil || kept.Person != "egret#sara" {
		t.Fatalf("the challenge is not in the run database: %+v %v", kept, err)
	}
}

// @obligation AC-87
func TestConfirmPageReadsUsedLinksFromTheRunDatabase(t *testing.T) {
	opened := openedStore(t)
	held := memory.New()
	if err := held.CreateApproval(store.Approval{
		ID: "ap-1", RunID: "run-1", Approvers: []string{"sara"}, Count: 1, Status: store.ApprovalPending,
	}); err != nil {
		t.Fatal(err)
	}
	key := make([]byte, mailconfirm.KeySize)
	links, err := mailconfirm.NewLinks(key)
	if err != nil {
		t.Fatal(err)
	}
	token, err := links.Seal(mailconfirm.Link{
		ID: "link-1", Approval: "ap-1", Run: "run-1", To: "sara", Title: "Refund", Expires: at().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if first, err := opened.UsedLinks().Spend(context.Background(), "link-1", at().Add(time.Hour)); err != nil || !first {
		t.Fatalf("another replica could not spend the link: %v %v", first, err)
	}
	in := inputs(t, settings{MailLinkKey: base64.StdEncoding.EncodeToString(key)})
	in.Store, in.Spent = held, opened.UsedLinks()
	w, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	server := &fakeServer{}
	mux := http.NewServeMux()
	for _, r := range w.routes {
		if r.pattern == mailconfirm.Prefix {
			mux.Handle(r.pattern, r.handler(server))
		}
	}
	got := httptest.NewRecorder()
	mux.ServeHTTP(got, httptest.NewRequestWithContext(t.Context(), http.MethodGet, mailconfirm.Prefix+token, nil))
	if !strings.Contains(html.UnescapeString(got.Body.String()), mailconfirm.UsedText) {
		t.Fatalf("a link used on another replica did not read as used: %d %s", got.Code, got.Body.String())
	}
}
