// Command pageserver serves the real server pages to the browser tests of packages/view: the passkey, Go live, widening
// and viewing link handlers and the page assets, over a temporary folder on an http://localhost origin. It prints one
// JSON line with the origin, the two waiting digests and the enrol codes, then serves until its stdin closes. The
// people and the codes are made up. It lives under testdata, so it is built only by the tests.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/golive"
	"github.com/baori-ai/baori/runtime/internal/egret/pages"
	"github.com/baori-ai/baori/runtime/internal/egret/passkey"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/egret/viewlink"
	"github.com/baori-ai/baori/runtime/internal/egret/widening"
	"github.com/baori-ai/baori/runtime/internal/scheduler"
)

// The made-up people of the policy, and the Egret origin the viewing link page takes a link from.
const (
	ada         = "01M8A2B3C4D5E6F7G8H9J0K1M2"
	grace       = "01M89HTRXP29V1Q0SWGP814FR5"
	egretOrigin = "https://egret.example"
)

// ready is the one line the tests read.
type ready struct {
	Origin   string            `json:"origin"`
	Release  string            `json:"release"`
	Widening string            `json:"widening"`
	Codes    map[string]string `json:"codes"`
}

// noPolicy is a policy store that holds no policy.
type noPolicy struct{ chain.PolicyStore }

func (noPolicy) Current() (chain.Signed, bool, error) { return chain.Signed{}, false, nil }

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "the page server could not serve:", err)
		os.Exit(1)
	}
}

func run() error {
	dir, err := os.MkdirTemp("", "baori-pageserver-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		return err
	}
	said := ready{
		Origin:  "http://localhost:" + port,
		Release: "sha256:" + strings.Repeat("a", 64), Widening: "sha256:" + strings.Repeat("b", 64),
	}
	mux, err := routes(dir, said)
	if err != nil {
		return err
	}
	if said.Codes, err = codes(dir); err != nil {
		return err
	}
	if err := json.NewEncoder(os.Stdout).Encode(said); err != nil {
		return err
	}
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		_ = server.Close()
	}()
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// codes issues a fresh enrol code for each person, and one for Grace that ran out a minute ago.
func codes(dir string) (map[string]string, error) {
	now := time.Now()
	out := map[string]string{}
	for name, one := range map[string]struct {
		person string
		at     time.Time
	}{"ada": {ada, now}, "grace": {grace, now}, "expired": {grace, now.Add(-passkey.CodeLife - time.Minute)}} {
		code, err := passkey.IssueCode(dir, one.person, one.at)
		if err != nil {
			return nil, err
		}
		out[name] = code
	}
	return out, nil
}

// limiter lets one browser ask far more often than a person would: the real budget is held by the Go tests.
func limiter() *chain.Limiter {
	return &chain.Limiter{PerMinute: 1000, InFlight: 10, Clock: scheduler.SystemClock{}}
}

// routes mounts the real handlers on their own patterns.
func routes(dir string, said ready) (*http.ServeMux, error) {
	verifier, err := passkey.New(passkey.Options{
		Dir: dir, Origin: said.Origin, Now: time.Now,
		Persons: func(context.Context) ([]string, error) { return []string{ada, grace}, nil },
	})
	if err != nil {
		return nil, err
	}
	live, err := goLive(dir, said.Release, verifier)
	if err != nil {
		return nil, err
	}
	wide, err := wider(dir, said.Widening, verifier)
	if err != nil {
		return nil, err
	}
	spent, err := viewlink.OpenSpent(filepath.Join(dir, "view-links.json"), time.Now)
	if err != nil {
		return nil, err
	}
	view := viewlink.NewHandler(viewlink.Options{
		Now: time.Now, Keys: func(context.Context) ([]dsse.Key, error) { return nil, nil }, Policies: noPolicy{},
		People: &seams.FakePeopleStore{}, Passkeys: verifier, Spent: spent, Limiter: limiter(),
		EgretOrigin: egretOrigin, Server: "srv-1",
	})
	enrol := passkey.NewHandler(passkey.HandlerOptions{Verifier: verifier, Limiter: limiter()})
	mux := http.NewServeMux()
	for pattern, handler := range map[string]http.Handler{
		chain.PasskeyEnrolPage: enrol, chain.PasskeyEnrolPattern: enrol, chain.ChallengePattern: enrol,
		chain.GoLivePagePattern: live, chain.GoLivePattern: live,
		chain.WideningPagePattern: wide, chain.WideningShowPattern: wide, chain.WideningPattern: wide,
		chain.ViewPagePattern: view, chain.ViewPattern: view,
		"GET " + pages.Prefix: pages.Assets(),
	} {
		mux.Handle(pattern, handler)
	}
	return mux, nil
}

// goLive is the Go live page with one release waiting for production.
func goLive(dir, release string, passkeys seams.PasskeyVerifier) (http.Handler, error) {
	store, err := golive.Open(dir)
	if err != nil {
		return nil, err
	}
	if err := store.Wait(context.Background(), "production", release); err != nil {
		return nil, err
	}
	signed := time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)
	return golive.NewHandler(golive.Options{
		Confirmations: store, Passkeys: passkeys, Now: time.Now, Limiter: limiter(),
		Facts: func(context.Context, string) (golive.Facts, error) {
			return golive.Facts{
				Signers:  []golive.Signer{{Name: "Ada Lovelace", Role: "Signed the release", At: signed}},
				Services: []string{"Stripe", "Postgres"},
			}, nil
		},
	}), nil
}

// wider is the widening page with one trust policy waiting.
func wider(dir, digest string, passkeys seams.PasskeyVerifier) (http.Handler, error) {
	store, err := widening.Open(dir)
	if err != nil {
		return nil, err
	}
	if err := store.Hold(context.Background(), seams.Widening{Digest: digest, PeopleAdded: 2}); err != nil {
		return nil, err
	}
	return widening.NewHandler(widening.Options{
		Widenings: store, Passkeys: passkeys, Policies: noPolicy{}, Now: time.Now, Limiter: limiter(),
		Apply: func(context.Context, chain.Signed) error { return nil },
	}), nil
}
