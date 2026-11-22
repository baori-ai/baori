// Package licence is the check that lets Momo run. It reads one thing, the grant module.momo in the verified
// permission snapshot, by its identifier and the snapshot's status, and fails closed: no snapshot, no grant, an
// unsigned snapshot and an expired snapshot all refuse. The allowance for development applies only under baori dev;
// a running guard, baori ship and baori deploy never get it.
package licence

import (
	"context"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/learning"
)

// Mode is where the check runs.
type Mode string

// The places a check runs. Only ModeDev allows Momo without a grant.
const (
	ModeGuard  Mode = "guard"
	ModeShip   Mode = "ship"
	ModeDeploy Mode = "deploy"
	ModeDev    Mode = "dev"
)

// Snapshot is the part of a permission snapshot the check reads: its grants by identifier, whether its signature was
// verified, and when it stops being valid, zero when it never does.
type Snapshot struct {
	Grants  []string
	Signed  bool
	Expires time.Time
	Starts  time.Time
}

// FromEgret reads the grants and the window of a permission snapshot, with whether the caller verified its signature.
func FromEgret(snapshot egret.PermissionSnapshot, verified bool) Snapshot {
	return Snapshot{
		Grants: snapshot.Grants, Signed: verified, Expires: unix(snapshot.Expires), Starts: unix(snapshot.NotBefore),
	}
}

func unix(seconds int64) time.Time {
	if seconds == 0 {
		return time.Time{}
	}
	return time.Unix(seconds, 0).UTC()
}

// Check says whether Momo may run: found says whether any snapshot is held at all. Under ModeDev anything that would
// refuse is allowed with the reason dev; in every other mode the refusal stands.
func Check(snapshot Snapshot, found bool, mode Mode, now time.Time) learning.Grant {
	refusal := refusalOf(snapshot, found, now)
	if refusal == "" {
		return learning.Grant{Allowed: true, Reason: learning.GrantGranted}
	}
	if mode == ModeDev {
		return learning.Grant{Allowed: true, Reason: learning.GrantDev}
	}
	return learning.Grant{Reason: refusal}
}

func refusalOf(snapshot Snapshot, found bool, now time.Time) string {
	switch {
	case !found:
		return learning.GrantNoGrant
	case !snapshot.Signed:
		return learning.GrantSnapshotUnsigned
	case !snapshot.Expires.IsZero() && !now.Before(snapshot.Expires):
		return learning.GrantSnapshotExpired
	case !snapshot.Starts.IsZero() && now.Before(snapshot.Starts):
		return learning.GrantNoGrant
	case !slices.Contains(snapshot.Grants, learning.GrantMomo):
		return learning.GrantNoGrant
	}
	return ""
}

// Source gives the verified permission snapshot the guard holds, and false when it holds none.
type Source interface {
	Snapshot(ctx context.Context) (Snapshot, bool, error)
}

// Checker is a learning.Entitlement over a snapshot source, run in one mode.
type Checker struct {
	Source Source
	Mode   Mode
}

var _ learning.Entitlement = Checker{}

// Momo checks the grant now. A source that cannot answer refuses as no grant: the check fails closed.
func (c Checker) Momo(ctx context.Context, now time.Time) learning.Grant {
	snapshot, found, err := c.Source.Snapshot(ctx)
	if err != nil {
		found = false
	}
	return Check(snapshot, found, c.Mode, now)
}
