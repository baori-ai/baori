package connections_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
)

const (
	onward     = "other.vendor.test"
	publicDial = "203.0.113.10:443"
	embeds     = "embeds"
)

// refusedWithNothingSent checks the fence refuses an answer of address with the reason why and sends no byte.
func refusedWithNothingSent(t *testing.T, address, why string) {
	t.Helper()
	s, _, table := fenced(t, connections.Connection{})
	resolver := vendortest.NewResolver().Answer(vendor, address)
	network := table.Network(pay, connections.Fence{Resolver: resolver, Dial: s.Dial, Roots: s.Roots()}, 0)
	_, _, err := fetch(t, network, "https://"+vendor+"/")
	if !errors.Is(err, connections.ErrFenced) || !strings.Contains(err.Error(), why) || len(s.Dialed()) != 0 {
		t.Errorf("%s must be refused as %s with nothing dialled, got %v after %v", address, why, err, s.Dialed())
	}
}

// reachedAtThatAddress checks the fence lets an answer of address through and dials that address itself.
func reachedAtThatAddress(t *testing.T, address string) {
	t.Helper()
	s, _, table := fenced(t, connections.Connection{})
	resolver := vendortest.NewResolver().Answer(vendor, address)
	network := table.Network(pay, connections.Fence{Resolver: resolver, Dial: s.Dial, Roots: s.Roots()}, 0)
	status, _, err := fetch(t, network, "https://"+vendor+"/")
	if err != nil || status != http.StatusOK {
		t.Fatalf("%s must be reached, got %d %v", address, status, err)
	}
	if dialed := s.Dialed(); len(dialed) != 1 || dialed[0] != "["+address+"]:443" {
		t.Errorf("the checked address %s must be the one dialled, got %v", address, dialed)
	}
}

// @obligation AC-5
// @obligation SV-10
func TestAC5NAT64OfANonPublicIPv4IsRefusedBeforeAByteIsSentAndNAT64OfAPublicOneIsReached(t *testing.T) {
	for _, address := range []string{
		"64:ff9b::7f00:1", "64:ff9b::a00:1", "64:ff9b::c0a8:101", "64:ff9b::ac10:1", "64:ff9b::6440:1",
		"64:ff9b::a9fe:a9fe", "64:ff9b::0:1", "64:ff9b::c000:1", "64:ff9b::c612:1", "64:ff9b::f000:1",
		"64:ff9b::e000:1", "64:ff9b::ffff:ffff",
	} {
		refusedWithNothingSent(t, address, "a NAT64 address that "+embeds)
	}
	reachedAtThatAddress(t, "64:ff9b::cb00:710a")
}

// @obligation AC-5
// @obligation SV-10
func TestAC5ARedirectToANameAnsweringNAT64OfTheMetadataAddressIsRefusedAtItsDial(t *testing.T) {
	s, resolver, _ := fenced(t, connections.Connection{})
	resolver.Answer(onward, "64:ff9b::a9fe:a9fe")
	s.Script(vendortest.Answer{Status: http.StatusFound, Header: map[string]string{"Location": "https://" + onward + "/"}})
	table := &connections.Table{Format: 1, Connections: map[string]connections.Connection{
		pay: {Driver: stripeDriver, Hosts: []string{vendor, onward}},
	}}
	network := table.Network(pay, connections.Fence{Resolver: resolver, Dial: s.Dial, Roots: s.Roots()}, 0)
	_, _, err := fetch(t, network, "https://"+vendor+"/")
	if !errors.Is(err, connections.ErrFenced) || !strings.Contains(err.Error(), embeds) {
		t.Errorf("the redirect must be refused by the fence, got %v", err)
	}
	if dialed := s.Dialed(); len(dialed) != 1 || dialed[0] != publicDial {
		t.Errorf("only the first public address may be dialled, got %v", dialed)
	}
}

// @obligation AC-6
// @obligation SV-11
func TestAC6LocalUseNAT64HidingANonPublicIPv4AtAnyPrefixLengthIsRefusedAndAPublicOneIsReached(t *testing.T) {
	for _, address := range []string{
		"64:ff9b:1:a9fe:a9:fe08:808:808", "64:ff9b:1:a00:0:108:808:808",
		"64:ff9b:1:8a9:fe:a9fe:808:808", "64:ff9b:1:80a:0:1:808:808",
		"64:ff9b:1:808:a9:fea9:fe08:808", "64:ff9b:1:808:a:0:108:808",
		"64:ff9b:1:808:8:808:a9fe:a9fe", "64:ff9b:1:808:8:808:a00:1",
	} {
		refusedWithNothingSent(t, address, "a NAT64 address that "+embeds)
	}
	refusedWithNothingSent(t, "64:ff9b:1:808:808:808:808:808", "its reserved bits 64 to 71 set")
	reachedAtThatAddress(t, "64:ff9b:1:808:8:808:808:808")
}

// @obligation AC-7
// @obligation SV-12
func TestAC7A6to4AddressHidingANonPublicIPv4IsRefusedAndOneHidingAPublicIPv4IsReached(t *testing.T) {
	for _, address := range []string{"2002:7f00:1::1", "2002:a00:1::1", "2002:a9fe:a9fe::1", "2002:6440:1::1"} {
		refusedWithNothingSent(t, address, "a 6to4 address that "+embeds)
	}
	reachedAtThatAddress(t, "2002:cb00:710a::1")
}

// @obligation AC-8
// @obligation SV-13
func TestAC8AnIPv4CompatibleAddressHidingANonPublicIPv4IsRefused(t *testing.T) {
	for _, address := range []string{"::7f00:1", "::a00:1", "::a9fe:a9fe", "::c0a8:101", "::6440:1", "::0.0.0.2"} {
		refusedWithNothingSent(t, address, "an IPv4-compatible address that "+embeds)
	}
}

// @obligation AC-9
// @obligation SV-14
func TestAC9TheFourSpecialUseIPv4RangesAndEveryTeredoAddressAreRefused(t *testing.T) {
	for _, address := range []string{
		"0.0.0.1", "0.255.255.255", "192.0.0.1", "192.0.0.255", "198.18.0.1", "198.19.255.255", "240.0.0.1",
		"255.255.255.254", "::ffff:198.18.0.1",
	} {
		refusedWithNothingSent(t, address, "a special-use address")
	}
	for _, address := range []string{"2001::1", "2001:0:4136:e378:8000:63bf:3fff:fdd2", "2001:0:ffff:ffff::"} {
		refusedWithNothingSent(t, address, "a Teredo tunnel address")
	}
	reachedAtThatAddress(t, "2001:db9::1")
}
