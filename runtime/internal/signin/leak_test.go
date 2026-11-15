package signin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

// sweep gathers everything the guard says or writes over a whole sign-in life, for a scan for fixture values.
type sweep struct {
	r    *rig
	said []string
}

func (w *sweep) page(method, target string, form url.Values) {
	_, text := w.r.serve(method, target, form)
	w.said = append(w.said, text)
}

func (w *sweep) call() {
	if _, err := w.r.s.Token(context.Background(), calendar, tenant, ann); err != nil {
		w.said = append(w.said, err.Error())
	}
}

func (w *sweep) signIn(extra string) {
	address, err := w.r.s.Start(w.r.link(calendar, ann))
	if err != nil {
		w.r.t.Fatal(err)
	}
	back := w.r.approve(address, ann, extra)
	w.page(http.MethodGet, BackPath+"?"+back.Encode(), nil)
	w.page(http.MethodGet, BackPath+"?"+back.Encode(), nil)
}

// life signs in, renews, fails to renew, is refused, signs in again and withdraws.
func (w *sweep) life() {
	w.page(http.MethodGet, StartPath+"?link="+w.r.link(calendar, ann), nil)
	w.signIn("")
	w.r.o.Set(func(s *vendortest.OAuthScript) { s.Rotate = true })
	w.r.clock.add(time.Hour)
	w.call()
	w.r.o.Set(func(s *vendortest.OAuthScript) { s.Down = true })
	w.r.clock.add(time.Hour)
	w.call()
	w.r.o.Set(func(s *vendortest.OAuthScript) { s.Down, s.RejectRefresh = false, true })
	w.call()
	w.call()
	w.r.o.Set(func(s *vendortest.OAuthScript) { s.RejectRefresh, s.RejectCode = false, true })
	w.signIn("")
	w.r.o.Set(func(s *vendortest.OAuthScript) { s.RejectCode = false })
	w.signIn("&deny=1")
	w.signIn("")
	w.r.o.Set(func(s *vendortest.OAuthScript) { s.Down = true })
	w.page(http.MethodPost, WithdrawPath, url.Values{linkField: {w.r.link(calendar, ann)}})
}

func TestAC11NoFixtureValueReachesTheStoreAnEventALogASentenceOrAPage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "baori.db")
	kept, err := embedded.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	r := newRigOn(t, kept)
	w := &sweep{r: r}
	w.life()
	_ = kept.Close()
	raw, _ := os.ReadFile(filepath.Clean(path))
	wal, _ := os.ReadFile(filepath.Clean(path + "-wal"))
	compiled, _ := json.Marshal(table())
	logged := &bytes.Buffer{}
	logger := slog.New(slog.NewTextHandler(logged, nil))
	for _, e := range r.events {
		logger.Info("connection sign-in", "kind", e.Kind, "who", e.Who, "whose", e.Whose, "reason", e.Reason)
	}
	everything := map[string]string{
		"store": string(raw) + string(wal), "events": fmt.Sprintf("%+v", r.events),
		"sentences and pages": strings.Join(w.said, "\n"), "compiled output": string(compiled),
		"log": logged.String(),
	}
	for where, text := range everything {
		for _, canary := range []string{r.o.Canary, r.o.Secret} {
			if strings.Contains(text, canary) {
				t.Errorf("the %s holds a fixture value", where)
			}
		}
	}
	if len(r.events) < 3 || len(w.said) < 8 {
		t.Fatalf("the sweep must cover the whole life, got %d events and %d sentences", len(r.events), len(w.said))
	}
}
