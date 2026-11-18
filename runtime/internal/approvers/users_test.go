package approvers_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/approvers"
)

// saraSubject is the subject Sara signs in with at the shop issuer.
const (
	saraSubject = "00u-sara"
	shopIssuer  = "shop"
)

func TestAC28OnlyTheMappedIssuerPlusSubjectHoldsTheRole(t *testing.T) {
	directory, err := approvers.Parse([]byte(`{"format":1,"people":{` +
		`"sara":{"roles":["support-lead"],"channels":{},"users":{"shop":"00u-sara"}},` +
		`"sam":{"roles":[],"channels":{},"users":{"partner":"00u-sara","shop":"00u-sam"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		issuer, subject, want string
	}{
		"shop sara":                   {shopIssuer, saraSubject, "sara"},
		"same subject, other issuer":  {"partner", saraSubject, "sam"},
		"same email, another subject": {shopIssuer, "00u-sam", "sam"},
		"an email is never a subject": {shopIssuer, "team@shop.example", ""},
		"an unknown issuer":           {"other", saraSubject, ""},
	}
	for name, c := range cases {
		who, found := directory.LookupUser(c.issuer, c.subject)
		if who.Name != c.want || found != (c.want != "") {
			t.Errorf("%s: got %q %v, want %q", name, who.Name, found, c.want)
		}
	}
	if who, _ := directory.LookupUser("partner", saraSubject); len(who.Roles) != 0 {
		t.Errorf("the same subject under another issuer holds %v", who.Roles)
	}
}

func TestAC28TheFileFindsASignedInPersonByIssuerAndSubject(t *testing.T) {
	path := filepath.Join(t.TempDir(), "approvers.json")
	text := `{"format":1,"people":{"sara":{"roles":["lead"],"channels":{},"users":{"shop":"00u-sara"}}}}`
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	who, found, err := approvers.File{Path: path}.LookupUser(shopIssuer, saraSubject)
	if err != nil || !found || who.Name != "sara" || who.Roles[0] != "lead" {
		t.Errorf("got %+v %v %v", who, found, err)
	}
	if _, found, _ := (approvers.File{Path: path}).LookupUser(shopIssuer, ""); found {
		t.Error("an empty subject named someone")
	}
}
