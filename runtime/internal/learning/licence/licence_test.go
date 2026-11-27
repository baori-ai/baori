package licence_test

import (
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/learning"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
	"github.com/baori-ai/baori/runtime/internal/learning/licence/licencetest"
)

// noon is the moment every check runs at.
func noon() time.Time { return time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC) }

const days = 24 * time.Hour

// @obligation AC-71
// TestAc71TheLicenceFollowsTheAccountOnOneClock checks the six licences I34 names: valid runs, closed stops and
// keeps data, problem runs, a reversed closed renews at once, one renewed 8 days ago runs and an ended one starts
// nothing.
func TestAc71TheLicenceFollowsTheAccountOnOneClock(t *testing.T) {
	kit := licencetest.New(t, licence.Momo)
	keys := kit.Keys(t)
	cases := map[string]struct {
		issued time.Time
		state  string
		run    bool
		reason string
	}{
		"a valid licence":          {noon().Add(-days), licence.AccountOpen, true, learning.GrantGranted},
		"a closed account":         {noon().Add(-days), licence.AccountClosed, false, licence.ReasonClosed},
		"a problem account":        {noon().Add(-days), licence.AccountProblem, true, learning.GrantGranted},
		"a licence renewed 8 days": {noon().Add(-8 * days), licence.AccountOpen, true, learning.GrantGranted},
		"an ended licence":         {noon().Add(-31 * days), licence.AccountOpen, false, licence.ReasonEnded},
	}
	for name, c := range cases {
		got := licence.Verify(keys, licence.Momo, kit.Sign(t, kit.Licence(c.issued, c.state)), noon())
		if got.Run != c.run || got.Reason != c.reason || got.Grant().Allowed != c.run {
			t.Errorf("%s: the check gave %+v, want run %v with %s", name, got, c.run, c.reason)
		}
	}
	closed := checked(t, kit, -days, licence.AccountClosed)
	if !closed.RenewNow || !strings.Contains(closed.Next, "stays on this server") {
		t.Errorf("a closed account gave %+v, want a renewal at once and the data kept", closed)
	}
	reopened := licence.Verify(keys, licence.Momo, kit.Sign(t, kit.Licence(noon(), licence.AccountOpen)), noon())
	if !reopened.Run {
		t.Errorf("the licence renewed when closed was reversed gave %+v", reopened)
	}
}

// @obligation AC-72
// TestAc72ABadLicenceFailsClosedWithANextStep refuses a licence signed by another key, one for another store agent
// and one checked at day 30 plus one second, each with a next step.
func TestAc72ABadLicenceFailsClosedWithANextStep(t *testing.T) {
	kit, other := licencetest.New(t, licence.Momo), licencetest.New(t, licence.Momo)
	stranger := licencetest.New(t, "scout")
	stranger.KeyID = kit.KeyID
	issued, open := noon().Add(-30*days), licence.AccountOpen
	cases := map[string]struct {
		envelope []byte
		at       time.Time
		reason   string
	}{
		"a bad signature":       {other.Sign(t, kit.Licence(noon(), open)), noon(), licence.ReasonUnsigned},
		"the wrong store agent": {kit.Sign(t, stranger.Licence(noon(), open)), noon(), licence.ReasonWrongAgent},
		"day 30 plus one second": {
			kit.Sign(t, kit.Licence(issued, open)), noon().Add(time.Second), licence.ReasonEnded,
		},
		"day 30 itself, with no grace": {kit.Sign(t, kit.Licence(issued, open)), noon(), licence.ReasonEnded},
		"no envelope at all":           {[]byte(`{}`), noon(), licence.ReasonUnsigned},
		"a licence issued in an hour": {
			kit.Sign(t, kit.Licence(noon().Add(time.Hour), open)), noon(), licence.ReasonNotYet,
		},
		"a licence lasting 31 days":    {kit.Sign(t, longer(kit, noon())), noon(), licence.ReasonShape},
		"a licence naming another key": {kit.Sign(t, renamed(kit, noon())), noon(), licence.ReasonUnsigned},
	}
	for name, c := range cases {
		got := licence.Verify(kit.Keys(t), licence.Momo, c.envelope, c.at)
		if got.Run || got.Reason != c.reason || got.Next == "" {
			t.Errorf("%s: the check gave %+v, want a refusal %s with a next step", name, got, c.reason)
		}
	}
	if got := licence.Verify(kit.Keys(t), licence.Momo, kit.Sign(t, kit.Licence(issued, licence.AccountOpen)),
		noon().Add(-time.Second)); !got.Run {
		t.Errorf("day 30 less one second gave %+v, want it to run", got)
	}
}

// @obligation AC-73
// TestAc73AMissedRenewalKeepsWorkingWithANotice runs a licence whose weekly renewal was missed, from the first missed
// renewal until day 30, with a plain notice naming the day it ends; a licence renewed on time shows none.
func TestAc73AMissedRenewalKeepsWorkingWithANotice(t *testing.T) {
	kit := licencetest.New(t, licence.Momo)
	for _, age := range []time.Duration{7 * days, 8 * days, 29 * days} {
		got := checked(t, kit, -age, licence.AccountOpen)
		if !got.Run || !strings.Contains(got.Notice, "not renewed this week") || !strings.Contains(got.Notice, "UTC") {
			t.Errorf("a licence issued %v ago gave %+v, want it running with a notice", age, got)
		}
	}
	fresh := checked(t, kit, -6*days, licence.AccountOpen)
	if !fresh.Run || fresh.Notice != "" {
		t.Errorf("a licence renewed on time gave %+v, want no notice", fresh)
	}
	problem := checked(t, kit, -days, licence.AccountProblem)
	if !strings.Contains(problem.Notice, "problem") {
		t.Errorf("a problem account gave %+v, want a notice", problem)
	}
}

func longer(kit licencetest.Kit, issued time.Time) (doc licenceDoc) {
	doc = kit.Licence(issued, licence.AccountOpen)
	doc.ExpiresAt = kit.Licence(issued.Add(days), licence.AccountOpen).ExpiresAt
	return doc
}

func renamed(kit licencetest.Kit, issued time.Time) (doc licenceDoc) {
	doc = kit.Licence(issued, licence.AccountOpen)
	doc.KeyID = "eliyce-licence-other"
	return doc
}

// checked verifies, at noon, the kit's licence issued at noon plus offset on an account in state.
func checked(t *testing.T, kit licencetest.Kit, offset time.Duration, state string) licence.Verdict {
	t.Helper()
	return licence.Verify(kit.Keys(t), licence.Momo, kit.Sign(t, kit.Licence(noon().Add(offset), state)), noon())
}
