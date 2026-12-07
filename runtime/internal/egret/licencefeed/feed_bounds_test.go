package licencefeed_test

import (
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/licencefeed"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
)

// good is an envelope the counting renewer takes.
const good = "good"

// counting is a renewer that counts the envelopes it is handed and refuses the ones named "bad".
type counting struct{ calls int }

func (c *counting) Renew(envelope []byte) (licence.Renewed, error) {
	c.calls++
	if string(envelope) == "bad" {
		return licence.Renewed{}, errors.New("not signed by the licence key")
	}
	return licence.Renewed{}, nil
}

// @obligation AC-43
// TestAC43AFeedHandsTheRenewerNoMoreThanTheContractCarries proves a reply longer than egret.MaxLicences has only its
// first MaxLicences envelopes handed on, so a hostile relay cannot make the renewer verify without end.
func TestAC43AFeedHandsTheRenewerNoMoreThanTheContractCarries(t *testing.T) {
	renewer := &counting{}
	feed := licencefeed.New(renewer, nil)
	envelopes := make([]string, egret.MaxLicences+5)
	for i := range envelopes {
		envelopes[i] = good
	}
	feed.Take(envelopes)
	if renewer.calls != egret.MaxLicences || feed.Taken() != int64(egret.MaxLicences) {
		t.Errorf("the renewer was handed %d and %d were taken, want %d", renewer.calls, feed.Taken(), egret.MaxLicences)
	}
}

// @obligation AC-43
// TestAC43AFeedWithNoRenewerOrNoLogTakesNothingAndNeverPanics proves a nil feed and a feed with no renewer drop the
// licences quietly, and a refusal with no log is still counted.
func TestAC43AFeedWithNoRenewerOrNoLogTakesNothingAndNeverPanics(t *testing.T) {
	var none *licencefeed.Feed
	none.Take([]string{good})
	bare := licencefeed.New(nil, nil)
	bare.Take([]string{good})
	if bare.Taken() != 0 || bare.Refused() != 0 {
		t.Errorf("a feed with no renewer took %d and refused %d", bare.Taken(), bare.Refused())
	}
	quiet := licencefeed.New(&counting{}, nil)
	quiet.Take([]string{"bad", good})
	if quiet.Taken() != 1 || quiet.Refused() != 1 {
		t.Errorf("a feed with no log took %d and refused %d, want 1 and 1", quiet.Taken(), quiet.Refused())
	}
}
