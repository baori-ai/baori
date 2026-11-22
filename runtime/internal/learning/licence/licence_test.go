package licence_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
)

const (
	reasonGranted  = "granted"
	reasonNoGrant  = "no-grant"
	reasonDev      = "dev"
	reasonUnsigned = "snapshot-unsigned"
	reasonExpired  = "snapshot-expired"
)

func now() time.Time { return time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC) }

type held struct {
	snapshot licence.Snapshot
	found    bool
	err      error
}

func (h held) Snapshot(context.Context) (licence.Snapshot, bool, error) {
	return h.snapshot, h.found, h.err
}

// @obligation AC-82
// TestTheLicenceCheckFailsClosed runs the four snapshots in a guard, in baori ship and under baori dev.
func TestTheLicenceCheckFailsClosed(t *testing.T) {
	granted := licence.Snapshot{Grants: []string{learning.GrantMomo, "other"}, Signed: true, Expires: now().Add(time.Hour)}
	without := licence.Snapshot{Grants: []string{"other"}, Signed: true, Expires: now().Add(time.Hour)}
	unsigned := licence.Snapshot{Grants: []string{learning.GrantMomo}, Expires: now().Add(time.Hour)}
	expired := licence.Snapshot{Grants: []string{learning.GrantMomo}, Signed: true, Expires: now()}
	early := licence.Snapshot{Grants: []string{learning.GrantMomo}, Signed: true, Starts: now().Add(time.Minute)}
	forever := licence.Snapshot{Grants: []string{learning.GrantMomo}, Signed: true}
	cases := []struct {
		name  string
		snap  licence.Snapshot
		found bool
		mode  licence.Mode
		want  learning.Grant
	}{
		{"granted in a guard", granted, true, licence.ModeGuard, learning.Grant{Allowed: true, Reason: reasonGranted}},
		{"granted in ship", granted, true, licence.ModeShip, learning.Grant{Allowed: true, Reason: reasonGranted}},
		{"granted without an end", forever, true, licence.ModeGuard, learning.Grant{Allowed: true, Reason: reasonGranted}},
		{
			"granted in dev stays granted", granted, true, licence.ModeDev, learning.Grant{Allowed: true, Reason: reasonGranted},
		},
		{"no grant in a guard", without, true, licence.ModeGuard, learning.Grant{Reason: reasonNoGrant}},
		{"no snapshot in a guard", licence.Snapshot{}, false, licence.ModeGuard, learning.Grant{Reason: reasonNoGrant}},
		{"not yet valid", early, true, licence.ModeGuard, learning.Grant{Reason: reasonNoGrant}},
		{"unsigned in a guard", unsigned, true, licence.ModeGuard, learning.Grant{Reason: reasonUnsigned}},
		{"expired in a guard", expired, true, licence.ModeGuard, learning.Grant{Reason: reasonExpired}},
		{"no grant in ship", without, true, licence.ModeShip, learning.Grant{Reason: reasonNoGrant}},
		{"unsigned in deploy", unsigned, true, licence.ModeDeploy, learning.Grant{Reason: reasonUnsigned}},
		{"expired in ship", expired, true, licence.ModeShip, learning.Grant{Reason: reasonExpired}},
		{"no grant in dev", without, true, licence.ModeDev, learning.Grant{Allowed: true, Reason: reasonDev}},
		{"no snapshot in dev", licence.Snapshot{}, false, licence.ModeDev, learning.Grant{Allowed: true, Reason: reasonDev}},
		{"expired in dev", expired, true, licence.ModeDev, learning.Grant{Allowed: true, Reason: reasonDev}},
	}
	for _, c := range cases {
		if got := licence.Check(c.snap, c.found, c.mode, now()); got != c.want {
			t.Errorf("%s: gave %+v, want %+v", c.name, got, c.want)
		}
	}
}

// @obligation AC-82
// TestTheCheckerFailsClosedWhenTheSourceCannotAnswer reads a snapshot through the entitlement and through an error.
func TestTheCheckerFailsClosedWhenTheSourceCannotAnswer(t *testing.T) {
	granted := held{snapshot: licence.Snapshot{Grants: []string{learning.GrantMomo}, Signed: true}, found: true}
	if got := (licence.Checker{Source: granted, Mode: licence.ModeGuard}).Momo(context.Background(), now()); !got.Allowed {
		t.Errorf("a granted snapshot gave %+v", got)
	}
	broken := held{err: errors.New("the snapshot is unreadable")}
	if got := (licence.Checker{Source: broken, Mode: licence.ModeGuard}).Momo(context.Background(), now()); got.Allowed ||
		got.Reason != learning.GrantNoGrant {
		t.Errorf("an unreadable snapshot gave %+v", got)
	}
}

// @obligation AC-82
// TestASnapshotFromEgretKeepsOnlyTheGrantsAndTheWindow reads a permission snapshot and its signature status.
func TestASnapshotFromEgretKeepsOnlyTheGrantsAndTheWindow(t *testing.T) {
	document := egret.PermissionSnapshot{
		Grants: []string{learning.GrantMomo}, Expires: now().Add(time.Hour).Unix(), NotBefore: now().Add(-time.Hour).Unix(),
	}
	got := licence.FromEgret(document, true)
	if !got.Signed || got.Expires.Unix() != document.Expires || got.Starts.Unix() != document.NotBefore ||
		len(got.Grants) != 1 {
		t.Errorf("the snapshot read as %+v", got)
	}
	if licence.FromEgret(egret.PermissionSnapshot{}, false).Expires != (time.Time{}) {
		t.Error("a snapshot with no end read as having one")
	}
	if !licence.Check(got, true, licence.ModeGuard, now()).Allowed {
		t.Error("a verified granted snapshot was refused")
	}
}
