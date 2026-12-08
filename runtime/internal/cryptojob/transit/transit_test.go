package transit

import (
	"crypto/tls"
	"crypto/x509"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

func shipped(t *testing.T) *suite.Suite {
	t.Helper()
	s, err := suite.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return s
}

func TestBaoriSettingsAreTLS13WithTheSuiteKeyExchangeOnly(t *testing.T) {
	s := shipped(t)
	roots := x509.NewCertPool()
	client, err := ForBaori(s, roots)
	if err != nil {
		t.Fatal(err)
	}
	server, err := ServerForBaori(s, []tls.Certificate{{}})
	if err != nil {
		t.Fatal(err)
	}
	want := []tls.CurveID{tls.X25519MLKEM768}
	for name, c := range map[string]*tls.Config{"client": client, "server": server} {
		if c.MinVersion != tls.VersionTLS13 || !slices.Equal(c.CurvePreferences, want) {
			t.Errorf("%s: MinVersion %x, curves %v", name, c.MinVersion, c.CurvePreferences)
		}
	}
	if client.RootCAs != roots || len(server.Certificates) != 1 {
		t.Error("the roots or certificates were not kept")
	}
}

func TestBaoriSettingsRefuseAnUnknownKeyExchangeOrNoSuite(t *testing.T) {
	odd := *shipped(t)
	odd.Transit.KeyExchange = "x25519"
	if _, err := ForBaori(&odd, nil); err == nil {
		t.Error("an unknown key exchange must be refused")
	}
	if _, err := ServerForBaori(nil, nil); err == nil {
		t.Error("no suite must be refused")
	}
}

func TestVendorSettingsStayAsToday(t *testing.T) {
	roots := x509.NewCertPool()
	c := Vendor(roots)
	if c.MinVersion != tls.VersionTLS12 || c.CurvePreferences != nil || c.RootCAs != roots {
		t.Errorf("vendor settings changed: %+v", c)
	}
	if ClassBaori == ClassVendor {
		t.Error("the classes must differ")
	}
}
