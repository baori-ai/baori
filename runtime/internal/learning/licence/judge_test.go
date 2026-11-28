package licence_test

import (
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
	"github.com/baori-ai/baori/runtime/internal/learning/licence/licencetest"
)

type licenceDoc = contract.Licence

// TestJudgeRefusesTimesAndStatesALicenceCannotHold refuses, as checkLicence does, a licence with a time that does
// not read, an expiry before issue, a renewal past 7 days or after expiry, and an account state no licence carries.
func TestJudgeRefusesTimesAndStatesALicenceCannotHold(t *testing.T) {
	kit := licencetest.New(t, licence.Momo)
	broken := map[string]func(*licenceDoc){
		"an issue that does not read": func(d *licenceDoc) { d.IssuedAt = "soon" },
		"an expiry before issue":      func(d *licenceDoc) { d.ExpiresAt = d.IssuedAt },
		"a renewal past 7 days":       func(d *licenceDoc) { d.RenewAfter = kit.Licence(noon().Add(days), "").RenewAfter },
		"a renewal at issue":          func(d *licenceDoc) { d.RenewAfter = d.IssuedAt },
		"an unknown account state":    func(d *licenceDoc) { d.AccountState = "paused" },
	}
	for name, breakIt := range broken {
		doc := kit.Licence(noon().Add(-days), licence.AccountOpen)
		breakIt(&doc)
		if got := licence.Judge(doc, licence.Momo, noon()); got.Run || got.Reason != licence.ReasonShape {
			t.Errorf("%s: judged %+v, want %s", name, got, licence.ReasonShape)
		}
	}
	short := kit.Licence(noon().Add(-days), licence.AccountOpen)
	short.ExpiresAt = contract.UtcTime(noon().Add(time.Hour).Format(time.RFC3339))
	short.RenewAfter = contract.UtcTime(noon().Add(30 * time.Minute).Format(time.RFC3339))
	if got := licence.Judge(short, licence.Momo, noon()); !got.Run || got.Ends.IsZero() {
		t.Errorf("a short licence judged %+v, want it to run until its end", got)
	}
}
