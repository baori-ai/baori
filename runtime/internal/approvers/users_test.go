package approvers_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/approvers"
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
		"shop sara":                   {"shop", "00u-sara", "sara"},
		"same subject, other issuer":  {"partner", "00u-sara", "sam"},
		"same email, another subject": {"shop", "00u-sam", "sam"},
		"an email is never a subject": {"shop", "team@shop.example", ""},
		"an unknown issuer":           {"other", "00u-sara", ""},
	}
	for name, c := range cases {
		who, found := directory.LookupUser(c.issuer, c.subject)
		if who.Name != c.want || found != (c.want != "") {
			t.Errorf("%s: got %q %v, want %q", name, who.Name, found, c.want)
		}
	}
	if who, _ := directory.LookupUser("partner", "00u-sara"); len(who.Roles) != 0 {
		t.Errorf("the same subject under another issuer holds %v", who.Roles)
	}
}

func TestAC28TheFileFindsASignedInPersonByIssuerAndSubject(t *testing.T) {
	path := filepath.Join(t.TempDir(), "approvers.json")
	text := `{"format":1,"people":{"sara":{"roles":["lead"],"channels":{},"users":{"shop":"00u-sara"}}}}`
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	who, found, err := approvers.File{Path: path}.LookupUser("shop", "00u-sara")
	if err != nil || !found || who.Name != "sara" || who.Roles[0] != "lead" {
		t.Errorf("got %+v %v %v", who, found, err)
	}
	if _, found, _ := (approvers.File{Path: path}).LookupUser("shop", ""); found {
		t.Error("an empty subject named someone")
	}
}
