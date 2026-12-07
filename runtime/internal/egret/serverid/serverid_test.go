package serverid_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/serverid"
)

const (
	srvOrigin  = "https://srv.example"
	srvPort    = "https://srv.example:8443"
	frontName  = "front"
	okOrigin   = "https://ok.example"
	srvHostKey = "srv.example"
)

func envOf(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

// @obligation AC-20
// TestAC20TheNameIsTheSettingElseTheHostWithItsPort proves the name is BAORI_SERVER_NAME, else the host of the origin
// with its port, also for a trailing slash, and that every identity it gives is one the contract mirror takes.
func TestAC20TheNameIsTheSettingElseTheHostWithItsPort(t *testing.T) {
	cases := []struct {
		env          map[string]string
		origin, name string
	}{
		{map[string]string{serverid.OriginSetting: srvOrigin}, srvOrigin, srvHostKey},
		{
			map[string]string{serverid.OriginSetting: srvPort},
			srvPort,
			srvHostKey + ":8443",
		},
		{
			map[string]string{serverid.OriginSetting: srvPort + "/"},
			srvPort,
			srvHostKey + ":8443",
		},
		{map[string]string{serverid.OriginSetting: "http://localhost:3000"}, "http://localhost:3000", "localhost:3000"},
		{
			map[string]string{serverid.OriginSetting: srvOrigin, serverid.NameSetting: frontName},
			srvOrigin, frontName,
		},
		{map[string]string{serverid.NameSetting: frontName}, "", ""},
		{map[string]string{serverid.OriginSetting: "http://[::1"}, "", ""},
		{map[string]string{}, "", ""},
	}
	for _, c := range cases {
		got := serverid.Of(envOf(c.env))
		if got.Origin != c.origin || got.Name != c.name {
			t.Errorf("%v gave %+v, want %q %q", c.env, got, c.origin, c.name)
		}
		if !egret.ValidServerIdentity(got.Origin, got.Name) {
			t.Errorf("%v gave an identity the contract mirror refuses: %+v", c.env, got)
		}
	}
	if got := serverid.Name(envOf(map[string]string{serverid.NameSetting: frontName})); got != "" {
		t.Errorf("the name setting with no origin gave %q, want no name", got)
	}
}

// @obligation AC-20
// TestAC20AnInvalidNameFallsBackToTheHostAndNoOriginGivesNoName proves the name checked is the name reported: a
// BAORI_SERVER_NAME out of the contract's shape gives the origin's host in both Name and Of, and a name set with no
// usable origin gives no name in either.
func TestAC20AnInvalidNameFallsBackToTheHostAndNoOriginGivesNoName(t *testing.T) {
	for _, bad := range []string{"has space", strings.Repeat("n", 129), "front/back", "naïve"} {
		env := envOf(map[string]string{serverid.OriginSetting: okOrigin, serverid.NameSetting: bad})
		if got := serverid.Name(env); got != "ok.example" {
			t.Errorf("the name %q gave %q, want the origin's host", bad, got)
		}
		if got := serverid.Of(env); got.Origin != okOrigin || got.Name != serverid.Name(env) {
			t.Errorf("the name %q reported %+v, want the name checked", bad, got)
		}
	}
	for _, origin := range []string{"", "http://srv.example", "https://srv.example/a"} {
		env := envOf(map[string]string{serverid.OriginSetting: origin, serverid.NameSetting: frontName})
		if got := serverid.Name(env); got != "" {
			t.Errorf("a name with the origin %q gave %q, want none", origin, got)
		}
		if got := serverid.Of(env); got != (serverid.Identity{}) {
			t.Errorf("a name with the origin %q reported %+v", origin, got)
		}
	}
}

// @obligation AC-26
// TestAC26AHostileOriginIsNeverGiven proves a path, a query, a login, a fragment, a scheme that is not https (http for
// localhost alone) and an origin over 255 characters give no identity, and the missing sentence says how to set it.
func TestAC26AHostileOriginIsNeverGiven(t *testing.T) {
	hostile := []string{
		"https://srv.example/a", "https://srv.example?q=1", "https://u:p@srv.example", "https://srv.example#f",
		"http://srv.example", "ftp://srv.example", srvHostKey, "https://", "https://srv.example//",
		"https://" + strings.Repeat("a", 260),
	}
	for _, raw := range hostile {
		env := envOf(map[string]string{serverid.OriginSetting: raw, serverid.NameSetting: frontName})
		if got := serverid.Of(env); got != (serverid.Identity{}) {
			t.Errorf("%q gave %+v", raw, got)
		}
		if note := serverid.Missing(env); !strings.Contains(note, serverid.OriginSetting) {
			t.Errorf("%q gave the sentence %q", raw, note)
		}
	}
	if note := serverid.Missing(envOf(nil)); !strings.Contains(note, "https://") {
		t.Errorf("no origin gave %q, want an example", note)
	}
	if note := serverid.Missing(envOf(map[string]string{serverid.OriginSetting: okOrigin})); note != "" {
		t.Errorf("a good origin gave %q", note)
	}
	badName := envOf(map[string]string{serverid.OriginSetting: okOrigin, serverid.NameSetting: "has space"})
	if got := serverid.Of(badName); got.Origin != okOrigin || got.Name != "ok.example" {
		t.Errorf("a name out of shape gave %+v, want the origin with its host", got)
	}
}
