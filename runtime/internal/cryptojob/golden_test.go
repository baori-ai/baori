package cryptojob_test

// @obligation AC-64
// The golden values below were computed with today's HMAC-SHA256 and HKDF-SHA256 code before the move to the jobs, so
// these tests prove the mac, keyedDigest and kdf jobs keep every stored digest, ticket and picture key byte-identical.

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain/picture"
	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/broadcast"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/memory/memorytest"
	"github.com/baori-ai/baori/runtime/internal/signing"
	"github.com/baori-ai/baori/runtime/internal/tickets"
)

const (
	goldenSeal    = "85573a61de7f4314b8f81d76f83e7b39e211822998889cc55cc5c32ea12ed4ba"
	goldenDigest  = "aff709d0f47d8abd13869f020532a9932124f39a719bb1819c67a63d38521552"
	goldenInput   = "72d930dfc0b015539d85cfca8ba4a8d398d5d582dcc33b5ac83c806f17959c5f"
	goldenSignIn  = "3f9530835aae22746803f5d8978558fe6bb4786298ac45475df6bb19e795a79d"
	goldenTicket  = "750de363933d7ef5af80f17f0feb59e466dd846edeb25867ee96504dd1496448"
	goldenSubject = "hmac-sha256:dcf638e9e3c29221393d3810a19d2d572f4b57d8b05ab9b1a0df1d8fad60f175"
	goldenFP      = "sha256:d3b00792b1c9cf7fe9b772e3371831611c85e3678b8d0e2b3dc359b4241ef992"
	goldenPicture = "hmac-sha256:c337054e9591dad716d080eed27b06082fc1461f7639fe45d1f8b18e24f75158"
	goldenStream  = "1be91705c45b41a17fb35f0a36e86f4d680197aed699d6d47897ce17c447d9ac"
	goldenVault   = "3cdd4ee3c92237958ffb4197c75c4a1f92744f9b737cf3dbfe8e2ea4b1b0e4e6"
	goldenRef     = `{"r":"run-1","p":"step/a","a":2,"d":1767225600}`
	goldenUntil   = 1767225600
	goldenRun     = "run-1"
)

// askTicket asks a stream ticket for the golden run.
func askTicket(t *testing.T, driver *broadcast.Driver) *httptest.ResponseRecorder {
	t.Helper()
	allow := func(*http.Request, string) bool { return true }
	w := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(`{"runId":"run-1"}`))
	driver.Tickets(allow).ServeHTTP(w, r)
	return w
}

func repeat(c string) []byte { return []byte(strings.Repeat(c, 32)) }

func hexOf(t *testing.T, b []byte, err error) string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}

// TestAC64TheJobsGiveTheGoldenValues pins each job's output. The picture vault (cmd/guard/phasehwire/vault.go) derives
// each tenant's key with exactly the kdf inputs here: the memory digest key, no salt, the info naming the tenant, 32
// bytes.
func TestAC64TheJobsGiveTheGoldenValues(t *testing.T) {
	root := cryptojob.RawSecret(repeat("r"))
	mac, err := cryptojob.MAC(root, []byte("baori memory seal key v1"))
	if got := hexOf(t, mac, err); got != goldenSeal {
		t.Errorf("the mac job gives %s, want %s", got, goldenSeal)
	}
	tag, err := cryptojob.KeyedDigest(cryptojob.RawSecret(repeat("d")), []byte("customer\x00c-42"))
	if got := "hmac-sha256:" + hexOf(t, tag, err); got != goldenSubject {
		t.Errorf("the keyedDigest job gives %s, want %s", got, goldenSubject)
	}
	key, err := cryptojob.DeriveKey(root, nil, "baori brain picture tenant key v1\x00default", 32)
	if got := hexOf(t, key, err); got != goldenVault {
		t.Errorf("the kdf job gives %s, want %s", got, goldenVault)
	}
}

func TestAC64MemoryKeysAndSubjectDigestsStayTheSame(t *testing.T) {
	keys := memorytest.Derive(t, repeat("r"))
	for name, pair := range map[string][2]string{
		"seal":    {hex.EncodeToString(keys.Seal), goldenSeal},
		"digest":  {hex.EncodeToString(keys.Digest), goldenDigest},
		"input":   {hex.EncodeToString(keys.Input), goldenInput},
		"sign-in": {hex.EncodeToString(keys.SignIn), goldenSignIn},
		"ticket":  {hex.EncodeToString(keys.Ticket), goldenTicket},
	} {
		if pair[0] != pair[1] {
			t.Errorf("the %s key derives to %s, want %s", name, pair[0], pair[1])
		}
	}
	if got := memorytest.Digest(t, repeat("d"), "customer", "c-42"); got != goldenSubject {
		t.Errorf("the subject digest is %s, want %s", got, goldenSubject)
	}
	if got := memorytest.Fingerprint(t, []byte("erase-salt"), "customer", "hmac-sha256:abc"); string(got) != goldenFP {
		t.Errorf("the erase receipt fingerprint is %s, want %s", got, goldenFP)
	}
}

// goldenTicketOf is the slow tool ticket of the golden ref as it always was made: the ref's wire JSON in unpadded
// base64url, a dot, and the standard library's HMAC-SHA256 of that text under the key, in unpadded base64url.
func goldenTicketOf(key []byte) string {
	body := base64.RawURLEncoding.EncodeToString([]byte(goldenRef))
	stamp := hmac.New(sha256.New, key)
	stamp.Write([]byte(body))
	return body + "." + base64.RawURLEncoding.EncodeToString(stamp.Sum(nil))
}

func TestAC64TicketsAndStreamTicketsStayTheSame(t *testing.T) {
	ref := tickets.Ref{RunID: goldenRun, Path: "step/a", Attempt: 2, Deadline: time.Unix(goldenUntil, 0)}
	token := tickets.Token([]byte("ticket-key"), ref)
	if want := goldenTicketOf([]byte("ticket-key")); token != want {
		t.Error("the slow tool ticket is not the HMAC-SHA256 ticket it always was")
	}
	opened, err := tickets.Open([]byte("ticket-key"), token, time.Unix(goldenUntil-1, 0))
	if err != nil || opened.RunID != goldenRun {
		t.Errorf("the golden ticket opens as %+v, %v", opened, err)
	}
	if _, err = tickets.Open([]byte("other-key"), token, time.Unix(goldenUntil-1, 0)); err == nil {
		t.Error("a ticket opens under another key")
	}

	driver := broadcast.New(broadcast.Config{
		Secret: []byte("ticket-secret"), Now: func() time.Time { return time.Unix(goldenUntil-300, 0) },
	})
	w := askTicket(t, driver)
	var ticket broadcast.Ticket
	if err = json.Unmarshal(w.Body.Bytes(), &ticket); err != nil || ticket.Mac != goldenStream {
		t.Errorf("the stream ticket is %+v (%v), want %s", ticket, err, goldenStream)
	}
}

func TestAC64PictureKeysStayTheSame(t *testing.T) {
	ctx := context.Background()
	sealer, err := memory.NewSealer(repeat("s"), bytes.NewReader(make([]byte, 4096)))
	if err != nil {
		t.Fatal(err)
	}
	keyring := picture.NewKeyring(sealer, &picture.MemoryVault{}, bytes.NewReader(repeat("p")))
	digest, err := keyring.Digest(ctx, "default", "email", "ada@example.com")
	if err != nil || digest != goldenPicture {
		t.Errorf("the picture digest is %s (%v), want %s", digest, err, goldenPicture)
	}
}

func TestAC64AnEmptyKeyGivesNoStampThatOpens(t *testing.T) {
	ref := tickets.Ref{RunID: goldenRun, Path: "step/a", Attempt: 2, Deadline: time.Unix(goldenUntil, 0)}
	if _, err := tickets.Open(nil, tickets.Token(nil, ref), time.Unix(goldenUntil-1, 0)); err == nil {
		t.Error("a ticket made with no key opens")
	}
	driver := broadcast.New(broadcast.Config{Now: func() time.Time { return time.Unix(goldenUntil-300, 0) }})
	w := askTicket(t, driver)
	if w.Code != http.StatusInternalServerError {
		t.Errorf("a stream with no secret answers %d", w.Code)
	}
	if _, err := cryptojob.MAC(cryptojob.RawSecret(nil), []byte("x")); err == nil {
		t.Error("the mac job takes an empty key")
	}
}

func TestAC64SigningReadsItsSchemesFromTheVendorList(t *testing.T) {
	listed, err := suite.Vendor()
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, scheme := range listed {
		if slices.ContainsFunc(scheme.Files, func(f string) bool {
			return strings.HasPrefix(f, "runtime/internal/signing/")
		}) {
			want = append(want, scheme.Name)
		}
	}
	got := signing.VendorSchemes()
	if !slices.Equal(got, want) {
		t.Errorf("signing allows %v, the vendor list names %v", got, want)
	}
	for _, name := range []string{signing.SchemeStripe, signing.SchemeSlack, signing.SchemeHMAC} {
		if !slices.Contains(got, name) {
			t.Errorf("the vendor list does not allow %s", name)
		}
	}
	now := time.Unix(goldenUntil, 0)
	body := []byte(`{"ok":true}`)
	stamp := signing.Stamp(now)
	header := http.Header{}
	header.Set(signing.DeliverySignatureHeader, signing.Sign("secret", stamp, body))
	header.Set(signing.DeliveryTimestampHeader, stamp)
	r := signing.Request{
		Scheme: signing.SchemeHMAC, Secret: "secret", Header: header, Body: body, Now: now,
		Headers: signing.DeliveryHeaders(),
	}
	if err = signing.Verify(r); err != nil {
		t.Errorf("a listed scheme's delivery is refused: %v", err)
	}
}
