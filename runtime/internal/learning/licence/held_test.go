package licence_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

// egretKey is a document key Egret signs with, made for the test.
func egretKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func encodedPublic(t *testing.T, key *ecdsa.PrivateKey) string {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(der)
}

// connectorState writes the connector's state holding a permission snapshot signed by key, and gives its path.
func connectorState(t *testing.T, key *ecdsa.PrivateKey, kid string, document egret.PermissionSnapshot) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "connector.json")
	state := egret.State{}
	if key != nil {
		token, err := signing.SignJWT(key, kid, document)
		if err != nil {
			t.Fatal(err)
		}
		state.Held.SnapshotToken = token
	}
	if err := egret.NewFileStore(path).Save(state); err != nil {
		t.Fatal(err)
	}
	return path
}

func settings(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

// @obligation AC-82
// TestTheGuardReadsTheVerifiedSnapshotTheConnectorHolds reads the permission snapshot from the connector's state and
// checks its signature against Egret's pinned document key: only a snapshot signed by that key with module.momo and
// in its window allows Momo in a guard, and baori dev alone is let through without one.
func TestTheGuardReadsTheVerifiedSnapshotTheConnectorHolds(t *testing.T) {
	for _, c := range heldCases(t) {
		if got := licence.Of(settings(c.env), c.dev).Momo(context.Background(), now()); got != c.want {
			t.Errorf("%s: gave %+v, want %+v", c.name, got, c.want)
		}
	}
}

type heldCase struct {
	name string
	env  map[string]string
	dev  bool
	want learning.Grant
}

func heldCases(t *testing.T) []heldCase {
	t.Helper()
	key, other := egretKey(t), egretKey(t)
	granted := egret.PermissionSnapshot{Grants: []string{learning.GrantMomo}, Expires: now().Add(time.Hour).Unix()}
	expired := egret.PermissionSnapshot{Grants: []string{learning.GrantMomo}, Expires: now().Unix()}
	public := encodedPublic(t, key)
	return []heldCase{
		{"signed and granted", map[string]string{
			licence.ConnectorState: connectorState(t, key, licence.DefaultKid, granted), licence.DocumentKey: public,
		}, false, learning.Grant{Allowed: true, Reason: reasonGranted}},
		{"signed under a named key id", map[string]string{
			licence.ConnectorState: connectorState(t, key, "egret-2", granted), licence.DocumentKey: public,
			licence.DocumentKid: "egret-2",
		}, false, learning.Grant{Allowed: true, Reason: reasonGranted}},
		{"signed by another key", map[string]string{
			licence.ConnectorState: connectorState(t, other, licence.DefaultKid, granted), licence.DocumentKey: public,
		}, false, learning.Grant{Reason: reasonUnsigned}},
		{"under a key id not pinned", map[string]string{
			licence.ConnectorState: connectorState(t, key, "egret-9", granted), licence.DocumentKey: public,
		}, false, learning.Grant{Reason: reasonUnsigned}},
		{"no document key", map[string]string{
			licence.ConnectorState: connectorState(t, key, licence.DefaultKid, granted),
		}, false, learning.Grant{Reason: reasonUnsigned}},
		{"a document key that does not parse", map[string]string{
			licence.ConnectorState: connectorState(t, key, licence.DefaultKid, granted),
			licence.DocumentKey:    base64.StdEncoding.EncodeToString([]byte("not a key")),
		}, false, learning.Grant{Reason: reasonUnsigned}},
		{"expired", map[string]string{
			licence.ConnectorState: connectorState(t, key, licence.DefaultKid, expired), licence.DocumentKey: public,
		}, false, learning.Grant{Reason: reasonExpired}},
		{"no snapshot held", map[string]string{
			licence.ConnectorState: connectorState(t, nil, "", granted), licence.DocumentKey: public,
		}, false, learning.Grant{Reason: reasonNoGrant}},
		{"no connector state", map[string]string{}, false, learning.Grant{Reason: reasonNoGrant}},
		{"a state file that is not there", map[string]string{
			licence.ConnectorState: filepath.Join(t.TempDir(), "absent.json"),
		}, false, learning.Grant{Reason: reasonNoGrant}},
		{"no snapshot under baori dev", map[string]string{}, true, learning.Grant{Allowed: true, Reason: reasonDev}},
	}
}

// @obligation AC-82
// TestABrokenConnectorStateFailsClosed refuses Momo when the connector's state cannot be read, and reads no settings
// at all as no snapshot.
func TestABrokenConnectorStateFailsClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "connector.json")
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	broken := licence.Of(settings(map[string]string{licence.ConnectorState: path}), false)
	if got := broken.Momo(context.Background(), now()); got.Allowed || got.Reason != reasonNoGrant {
		t.Errorf("a broken state gave %+v", got)
	}
	if _, found, err := licence.HeldFrom(nil).Snapshot(context.Background()); found || err != nil {
		t.Errorf("no settings held a snapshot: %v %v", found, err)
	}
}
