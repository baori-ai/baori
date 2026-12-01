package erase_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/erase"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

// guardAnswering is a guard whose subject erase answers status and body, and keeps what it was asked.
func guardAnswering(t *testing.T, status int, body string, asked *subjects.Asked) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/subjects/erase" || r.Header.Get("Authorization") != "Bearer "+opKey ||
			r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, `{"error":"wrong call"}`, http.StatusBadRequest)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(asked)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server
}

// opKey is a guard key holding personal-data.
const opKey = "privacy-key"

// subjectTarget is a subject erase of the made-up person.
func subjectTarget() erase.Target {
	return erase.Target{Scope: erase.ScopeSubject, Subject: erase.Subject{Kind: subjectKind, ID: subjectID}}
}

// @obligation AC-62 AC-69 PI-15
// TestAC62TheGuardRegistryListsEveryStoreItErased asks the guard's subject erase with the personal-data key and lists
// the guard's own records and every registered store under its receipt name.
func TestAC62TheGuardRegistryListsEveryStoreItErased(t *testing.T) {
	var asked subjects.Asked
	erased := `{"kind":"customer","digest":"` + registryDigest + `","records":2,"runs":1,"passages":0,"files":4,` +
		`"parts":{"shadow answers":1,"momo lessons":3}}`
	server := guardAnswering(t, http.StatusOK, erased, &asked)
	reached, err := erase.Guard{Base: server.URL + "/", Key: opKey}.EraseSubject(context.Background(), subjectTarget())
	if err != nil || reached.Digest != registryDigest || asked.ID != subjectID || asked.Kind != subjectKind {
		t.Fatalf("the guard gave %+v (%v) and was asked %+v", reached, err, asked)
	}
	names := []string{}
	for _, part := range reached.Parts {
		names = append(names, string(part.Part)+"="+jsonOf(part.Erased))
	}
	want := "memory_records=2 runs=1 knowledge_passages=0 run_files=4 momo_lessons=3 shadow_answers=1"
	if strings.Join(names, " ") != want {
		t.Fatalf("the parts are %v, want %s", names, want)
	}
}

func jsonOf(value any) string {
	raw, _ := json.Marshal(value)
	return string(raw)
}

// @obligation AC-62 PI-15
// TestAC62AGuardThatCannotEraseIsAnError: no guard, a refusal, an answer that is not an erase and a guard that is not
// there are each an error that never names the subject.
func TestAC62AGuardThatCannotEraseIsAnError(t *testing.T) {
	var asked subjects.Asked
	refusing := guardAnswering(t, http.StatusForbidden, `{"error":"`+subjects.Refused+`"}`, &asked)
	silent := guardAnswering(t, http.StatusInternalServerError, `not json`, &asked)
	odd := guardAnswering(t, http.StatusOK, `{"kind":"customer"}`, &asked)
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	for _, g := range []erase.Guard{
		{},
		{Base: refusing.URL, Key: opKey},
		{Base: silent.URL, Key: opKey},
		{Base: odd.URL, Key: opKey},
		{Base: gone.URL, Key: opKey},
		{Base: "http://bad host", Key: opKey},
	} {
		_, err := g.EraseSubject(context.Background(), subjectTarget())
		if err == nil || strings.Contains(err.Error(), subjectID) {
			t.Fatalf("the guard at %q gave %v", g.Base, err)
		}
	}
}

// @obligation AC-62 PI-15
// TestAC62AGuardThatFailsIsListedAsFailedAndTheFilesFindNothing: the receipt lists guard_stores as failed with its
// next step, and the parts here, which match by the digest the guard gives, find nothing.
func TestAC62AGuardThatFailsIsListedAsFailedAndTheFilesFindNothing(t *testing.T) {
	f := newFixture(t, erase.Options{Subjects: registry{fail: true}})
	got := post(t, f.handler, staging, erase.ScopeSubject, dsse.BundleMediaType,
		bundleOf(t, f.test, subjectRequestOf(staging, nonceA, f.now)))
	got.is(t, http.StatusCreated, "")
	first := got.receipt.Parts[0]
	if first.Part != erase.SubjectsPart || first.Failed != 1 || first.NextStep == nil || f.seen.Digest != "" {
		t.Fatalf("the receipt is %s", got.body)
	}
	unwired := newFixture(t, erase.Options{Subjects: erase.Guard{}})
	again := post(t, unwired.handler, staging, erase.ScopeSubject, dsse.BundleMediaType,
		bundleOf(t, unwired.test, subjectRequestOf(staging, nonceA, unwired.now)))
	if again.receipt.Parts[0].Part != erase.SubjectsPart || again.receipt.Parts[0].Failed != 1 {
		t.Fatalf("a server with no guard answered %s", again.body)
	}
}

// TestAGuardErasePointsAnOperatorOnlyKeyAtPersonalData tells a server with no guard, and a guard that refuses an
// operator-only key, to give the connector a guard key holding personal-data.
func TestAGuardErasePointsAnOperatorOnlyKeyAtPersonalData(t *testing.T) {
	var asked subjects.Asked
	refusing := guardAnswering(t, http.StatusForbidden, `{"error":"`+subjects.Refused+`"}`, &asked)
	for _, g := range []erase.Guard{{}, {Base: refusing.URL, Key: "operator-only-key"}} {
		_, err := g.EraseSubject(context.Background(), subjectTarget())
		if err == nil || !strings.Contains(err.Error(), "guard key holding personal-data") &&
			!strings.Contains(err.Error(), "guard key holds personal-data") {
			t.Errorf("the guard at %q gave %v", g.Base, err)
		}
	}
}
