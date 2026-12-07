// Package licencefeed hands the licences Egret relays on a sync reply to the runtime's licence renewer (AC-43).
//
// Egret only carries a licence. The renewer verifies the Eliyce signature itself, so this package adds no trust: a
// licence signed by any other key is refused even though Egret sent it. A bad licence never fails the sync, and
// nothing a licence holds reaches a log.
//
// Wiring, for cmd/connector serve:
//
//	clock := licence.NewClock(nil, licence.FolderFrom(env).Dir)
//	feed := licencefeed.New(licence.RenewerFrom(env, clock), logf)
//	connector.SetLicences(feed)
package licencefeed

import (
	"fmt"
	"sync/atomic"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/learning/licence"
)

// Renewer is the runtime's licence renewer. licence.Renewer is one.
type Renewer interface {
	Renew(envelope []byte) (licence.Renewed, error)
}

// Feed takes the licences of each sync reply. It is safe for concurrent use.
type Feed struct {
	renewer Renewer
	logf    func(format string, args ...any)
	taken   atomic.Int64
	refused atomic.Int64
}

var _ egret.LicenceSink = (*Feed)(nil)

// New returns a feed over a renewer. logf may be nil. It is told one plain line per refused licence, with the reason
// and never the licence.
func New(renewer Renewer, logf func(format string, args ...any)) *Feed {
	return &Feed{renewer: renewer, logf: logf}
}

// Take hands each envelope to the renewer. A refused one is counted and logged, then the rest go on.
func (f *Feed) Take(licences []string) {
	if f == nil || f.renewer == nil {
		return
	}
	for i, envelope := range licences {
		if i >= egret.MaxLicences {
			return
		}
		if _, err := f.renewer.Renew([]byte(envelope)); err != nil {
			f.refused.Add(1)
			f.say("a licence Egret relayed was not taken: %v", err)
			continue
		}
		f.taken.Add(1)
	}
}

// Taken is how many licences were taken since the feed began.
func (f *Feed) Taken() int64 { return f.taken.Load() }

// Refused is how many licences were refused since the feed began.
func (f *Feed) Refused() int64 { return f.refused.Load() }

func (f *Feed) say(format string, args ...any) {
	if f.logf != nil {
		f.logf("%s", fmt.Sprintf(format, args...))
	}
}
