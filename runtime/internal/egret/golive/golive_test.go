package golive

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/pages"
	"github.com/baori-ai/baori/runtime/internal/egret/passkey"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/egret/seams/seamstest"
)

const (
	personA    = "01M8A2B3C4D5E6F7G8H9J0K1M2"
	production = "production"
	digestA    = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	digestB    = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaab"
	formType   = "application/x-www-form-urlencoded"
	credential = "c0ffee"
	refundFile = "app/refund.ts"
)

type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }
func (c *clock) Sleep(ctx context.Context, d time.Duration) error {
	c.now = c.now.Add(d)
	return ctx.Err()
}

// rig is a Go live page over a real store, the fake passkey verifier and a fake AI diff source.
type rig struct {
	t         *testing.T
	clock     *clock
	store     *Store
	passkeys  *seams.FakePasskeyVerifier
	diffs     *seams.FakeDiffSource
	confirmed []seams.Confirmation
	h         http.Handler
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{t: t, clock: &clock{now: time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)}}
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r.store = store
	r.passkeys = &seams.FakePasskeyVerifier{
		Now: r.clock.Now, RPID: "runtime.example.test",
		Credentials: map[string]string{credential: personA},
	}
	r.diffs = &seams.FakeDiffSource{
		Marks: map[string]seams.AIMark{stagingEnvironment: {Environment: stagingEnvironment, ReleasesByAI: 2}},
		Diffs: map[string]seams.Diff{stagingEnvironment: {
			Files: []seams.DiffFile{{Path: refundFile, Added: 1, Removed: 1}},
			Lines: []seams.DiffLine{
				{Op: '-', File: refundFile, Text: "old"},
				{Op: '+', File: refundFile, Text: `<script>alert(1)</script>`},
			},
		}},
	}
	r.h = NewHandler(Options{
		Confirmations: store, Passkeys: r.passkeys, Diffs: r.diffs, Now: r.clock.Now,
		Limiter:     &chain.Limiter{PerMinute: 1000, InFlight: 10, Clock: r.clock},
		CoSigned:    func(context.Context, string) (time.Time, bool) { return r.clock.now, true },
		OnConfirmed: func(_ context.Context, c seams.Confirmation) { r.confirmed = append(r.confirmed, c) },
	})
	if err := store.Wait(context.Background(), production, digestA); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *rig) get(digest string) *httptest.ResponseRecorder {
	answer := httptest.NewRecorder()
	r.h.ServeHTTP(answer, httptest.NewRequestWithContext(context.Background(), http.MethodGet,
		"/_baori/v1/go-live/"+digest, nil))
	return answer
}

func (r *rig) post(path string, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", formType)
	answer := httptest.NewRecorder()
	r.h.ServeHTTP(answer, req)
	return answer
}

// answered is the posted form of a page that showed digest, answering a fresh challenge for the purpose and binding.
func (r *rig) answered(purpose seams.Purpose, binding, shown, cred string) url.Values {
	r.t.Helper()
	c, err := r.passkeys.Challenge(context.Background(), purpose, binding)
	if err != nil {
		r.t.Fatal(err)
	}
	id, _ := hex.DecodeString(cred)
	enc := base64.RawURLEncoding.EncodeToString
	return url.Values{
		passkey.FieldDigest: {shown}, passkey.FieldChallenge: {c.ID}, passkey.FieldCredential: {enc(id)},
		passkey.FieldClientData: {enc([]byte("{}"))}, passkey.FieldAuthenticatorData: {enc([]byte("data"))},
		passkey.FieldSignature: {enc(c.Bytes)},
	}
}

func wantPage(t *testing.T, answer *httptest.ResponseRecorder, status int, contains ...string) {
	t.Helper()
	body := answer.Body.String()
	if answer.Code != status || !strings.Contains(body, pages.Footer) ||
		answer.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("got %d %s, want %d through the page shell", answer.Code, body, status)
	}
	for _, want := range contains {
		if !strings.Contains(body, want) {
			t.Fatalf("got %s, want it to contain %q", body, want)
		}
	}
}

// @obligation UE-25
// TestUE25TheStorePassesTheSeamContractAndSurvivesARestart proves the Go live store passes the shared contract tests
// and keeps a confirmation across a reopen.
func TestUE25TheStorePassesTheSeamContractAndSurvivesARestart(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)
	seamstest.GoLiveConfirmations(t, store, now)
	again, _ := Open(dir)
	if c, ok, err := again.Confirmed(context.Background(), digestA); !ok || err != nil || !c.At.Equal(now) {
		t.Fatalf("got %+v, %v, %v after a reopen, want the confirmation kept", c, ok, err)
	}
}

// @obligation UE-25
// @obligation UE-28
// TestUE25ThePageShowsTheHeldReleaseBoundToItsDigest proves the Go live page shows the environment, the release
// digest, when it was co-signed and the AI mark sentence, with the See changes and Go live passkey forms bound to
// the digest, and never claims a full review ran.
func TestUE25ThePageShowsTheHeldReleaseBoundToItsDigest(t *testing.T) {
	r := newRig(t)
	answer := r.get(digestA)
	wantPage(t, answer, http.StatusOK, "<h1>Go live</h1>", production, digestA, "Co-signed with Touch ID",
		"26 November 2026 at 09:00 UTC", "2 releases by the AI since a person last signed.",
		`data-purpose="go-live" data-binding="`+digestA+`"`, `data-purpose="show"`, "See changes",
		"It does not say a full review ran.")
}

// @obligation UE-25
// @obligation AC-35
// TestUE25APasskeyConfirmationLetsTheReleaseGoLiveOnce proves a passkey assertion bound to the digest confirms the
// release and runs it, and a second post is one confirmation that runs nothing again.
func TestUE25APasskeyConfirmationLetsTheReleaseGoLiveOnce(t *testing.T) {
	r := newRig(t)
	path := "/_baori/v1/go-live/" + digestA
	wantPage(t, r.post(path, r.answered(seams.PurposeGoLive, digestA, digestA, credential)), http.StatusOK,
		"You confirmed this release.")
	wantPage(t, r.post(path, r.answered(seams.PurposeGoLive, digestA, digestA, credential)), http.StatusOK,
		"You confirmed this release.")
	c, ok, _ := r.store.Confirmed(context.Background(), digestA)
	if !ok || c.Person != personA || c.Environment != production || len(r.confirmed) != 1 {
		t.Fatalf("got %+v, %v and %d runs, want one confirmation by %s", c, ok, len(r.confirmed), personA)
	}
	wantPage(t, r.get(digestA), http.StatusOK, "You confirmed this release.")
}

// @obligation UE-25
// TestUE25ACrossSiteFormWithoutAPasskeyChangesNothing proves AC-56: a form posted from another site with the digest
// but no passkey assertion is refused and confirms nothing.
func TestUE25ACrossSiteFormWithoutAPasskeyChangesNothing(t *testing.T) {
	r := newRig(t)
	answer := r.post("/_baori/v1/go-live/"+digestA, url.Values{passkey.FieldDigest: {digestA}})
	wantPage(t, answer, http.StatusBadRequest, `data-code="passkey-refused"`)
	if _, ok, _ := r.store.Confirmed(context.Background(), digestA); ok || len(r.confirmed) != 0 {
		t.Fatal("got the release confirmed by a form with no passkey")
	}
}

// @obligation UE-25
// @obligation AC-35
// TestUE25AOneByteChangeAfterThePageLoadedIsRefused proves a release replaced after the page loaded cannot be
// confirmed from that page: the old digest no longer waits, and the new digest with the page's digest mismatches.
func TestUE25AOneByteChangeAfterThePageLoadedIsRefused(t *testing.T) {
	r := newRig(t)
	wantPage(t, r.get(digestA), http.StatusOK, digestA)
	if err := r.store.Wait(context.Background(), production, digestB); err != nil {
		t.Fatal(err)
	}
	wantPage(t, r.post("/_baori/v1/go-live/"+digestA, r.answered(seams.PurposeGoLive, digestA, digestA, credential)),
		http.StatusConflict, `data-code="golive-not-waiting"`)
	wantPage(t, r.post("/_baori/v1/go-live/"+digestB, r.answered(seams.PurposeGoLive, digestA, digestA, credential)),
		http.StatusBadRequest, `data-code="digest-mismatch"`)
	wantPage(t, r.post("/_baori/v1/go-live/"+digestB, r.answered(seams.PurposeGoLive, digestA, digestB, credential)),
		http.StatusBadRequest, `data-code="passkey-refused"`)
	if _, ok, _ := r.store.Confirmed(context.Background(), digestB); ok {
		t.Fatal("got the changed release confirmed by a passkey bound to the old digest")
	}
}

// @obligation UE-25
// TestUE25RefusalsReadAsTheirOwnPages proves a release that does not wait, a path that is not a digest and an
// unregistered passkey each answer their own refusal page.
func TestUE25RefusalsReadAsTheirOwnPages(t *testing.T) {
	r := newRig(t)
	wantPage(t, r.get(digestB), http.StatusConflict, `data-code="golive-not-waiting"`, "role=\"alert\"")
	wantPage(t, r.get("not-a-digest"), http.StatusBadRequest, `data-code="digest-mismatch"`)
	wantPage(t, r.post("/_baori/v1/go-live/"+digestA, r.answered(seams.PurposeGoLive, digestA, digestA, "beef")),
		http.StatusForbidden, `data-code="passkey-not-registered"`)
	wantPage(t, r.post("/_baori/v1/go-live/not-a-digest", url.Values{}), http.StatusBadRequest,
		`data-code="digest-mismatch"`)
	wantPage(t, r.post("/_baori/v1/go-live/"+digestB, r.answered(seams.PurposeGoLive, digestB, digestB, credential)),
		http.StatusConflict, `data-code="golive-not-waiting"`)
	big := url.Values{passkey.FieldDigest: {strings.Repeat("a", int(chain.PageMaxBody))}}
	if answer := r.post("/_baori/v1/go-live/"+digestA, big); answer.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("got %d, want body-too-large", answer.Code)
	}
}

// @obligation UE-27
// TestUE27SeeChangesShowsTheEscapedDiffAfterAPasskey proves "See changes" needs a passkey assertion of purpose show,
// then lists every changed file with its counts and the lines marked + and -, as escaped text.
func TestUE27SeeChangesShowsTheEscapedDiffAfterAPasskey(t *testing.T) {
	r := newRig(t)
	path := "/_baori/v1/go-live/" + digestA + "/changes"
	wantPage(t, r.post(path, url.Values{passkey.FieldDigest: {digestA}}), http.StatusBadRequest,
		`data-code="passkey-refused"`)
	answer := r.post(path, r.answered(seams.PurposeShow, digestA, digestA, credential))
	wantPage(t, answer, http.StatusOK, "<code>app/refund.ts</code></td><td>1</td><td>1</td>",
		"Lines starting with + were added.", "- app/refund.ts: old", "&#43; app/refund.ts: &lt;script&gt;",
		`data-purpose="go-live"`)
	if strings.Contains(answer.Body.String(), "<script>alert") || strings.Contains(answer.Body.String(), "data-diff-cut") {
		t.Fatal("got the AI's text as HTML or a cut note on a short diff")
	}
}

// @obligation UE-27
// TestUE27ADiffOverTwoThousandLinesSaysHowManyMore proves AC-39 on the page: the first 2,000 lines are shown and the
// page says how many more exist and that the full diff is on the laptop.
func TestUE27ADiffOverTwoThousandLinesSaysHowManyMore(t *testing.T) {
	r := newRig(t)
	lines := make([]seams.DiffLine, 2500)
	for i := range lines {
		lines[i] = seams.DiffLine{Op: '+', File: "a.ts", Text: "x"}
	}
	r.diffs.Diffs[stagingEnvironment] = seams.Diff{Files: []seams.DiffFile{{Path: "a.ts", Added: 2500}}, Lines: lines}
	answer := r.post("/_baori/v1/go-live/"+digestA+"/changes", r.answered(seams.PurposeShow, digestA, digestA,
		credential))
	wantPage(t, answer, http.StatusOK, "Showing the first 2,000 of 2,500 changed lines. 500 more are not shown here. "+
		"The full diff is on your laptop.")
	if n := strings.Count(answer.Body.String(), "&#43; a.ts: x"); n != 2000 {
		t.Fatalf("got %d lines, want 2000", n)
	}
}

// @obligation UE-27
// TestUE27TheMarkReadsAsASentence proves the mark sentence for none, one and many releases by the AI.
func TestUE27TheMarkReadsAsASentence(t *testing.T) {
	for n, want := range map[int]string{
		0: "No release by the AI since a person last signed.", 1: "1 release by the AI since a person last signed.",
		3: "3 releases by the AI since a person last signed.",
	} {
		if got := MarkSentence(n); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	if grouped(1234567) != "1,234,567" || grouped(12) != "12" {
		t.Fatal("got counts grouped wrong")
	}
}

// TestChangesWithNoDiffOrNoSource proves a release with no AI diff says so, a server with no diff source refuses
// See changes, and a diff that cannot be read, such as one with no unpacked source, says plainly it is not available.
func TestChangesWithNoDiffOrNoSource(t *testing.T) {
	r := newRig(t)
	delete(r.diffs.Diffs, stagingEnvironment)
	wantPage(t, r.post("/_baori/v1/go-live/"+digestA+"/changes", r.answered(seams.PurposeShow, digestA, digestA,
		credential)), http.StatusOK, "There are no changes by the AI to show")
	bare := NewHandler(Options{
		Confirmations: r.store, Passkeys: r.passkeys, Now: r.clock.Now,
		Limiter: chain.NewLimiter(r.clock),
	})
	r.h = bare
	wantPage(t, r.get(digestA), http.StatusOK)
	if strings.Contains(r.get(digestA).Body.String(), "See changes") {
		t.Fatal("got See changes with no diff source")
	}
	wantPage(t, r.post("/_baori/v1/go-live/"+digestA+"/changes", url.Values{}), http.StatusConflict)
	r.h = NewHandler(Options{
		Confirmations: r.store, Passkeys: r.passkeys, Diffs: failingDiffs{}, Now: r.clock.Now,
		Limiter: chain.NewLimiter(r.clock),
	})
	wantPage(t, r.post("/_baori/v1/go-live/"+digestA+"/changes", r.answered(seams.PurposeShow, digestA, digestA,
		credential)), http.StatusOK, "The diff is not available on this server for this release.")
	if !strings.Contains(r.get(digestA).Body.String(), "Go live") {
		t.Fatal("got no page when the mark fails")
	}
}

type failingDiffs struct{}

func (failingDiffs) Mark(context.Context, string) (seams.AIMark, error) {
	return seams.AIMark{}, errors.New("disk")
}

func (failingDiffs) AIDiff(context.Context, string, int) (seams.Diff, error) {
	return seams.Diff{}, errors.New("disk")
}
