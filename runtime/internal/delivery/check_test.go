package delivery_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/delivery"
	"github.com/baori-ai/baori/runtime/internal/entries"
)

func TestTheGuardStartRefusesReservedSharedOrUnsetSecretNamesAndNamesNoValue(t *testing.T) {
	table, err := entries.Parse([]byte(`{"entries":1,"routes":[],"deliveries":{` +
		`"a":{"url":"https://a.example/in","secret":"BAORI_HOOK"},` +
		`"b":{"url":"https://b.example/in","secret":"SHARED_HOOK"},` +
		`"c":{"url":"https://c.example/in","secret":"SHARED_HOOK"},` +
		`"d":{"url":"https://d.example/in","secret":"UNSET_HOOK"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	set := func(name string) (string, bool) { return testSecret, name != "UNSET_HOOK" }
	got := delivery.Check(table, set)
	if !errors.Is(got, delivery.ErrDeclaration) {
		t.Fatalf("got %v, want the declarations refused", got)
	}
	for _, part := range []string{"reserved secret name BAORI_HOOK", "b and c share", "UNSET_HOOK of the address d"} {
		if !strings.Contains(got.Error(), part) {
			t.Errorf("the refusal %q does not say %q", got, part)
		}
	}
	if strings.Contains(got.Error(), testSecret) {
		t.Error("the refusal holds a secret value")
	}
	if delivery.Check(nil, set) != nil {
		t.Error("no entries were refused")
	}
}
