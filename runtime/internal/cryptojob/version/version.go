// Package version is how two Baori servers agree on one crypto suite version (FR-24, FR-55, D175). A server states
// its own suite version and uses the newest version both know, and it never goes below its own floor. The floor is
// read from this server's own suite and customer setting, never from anything the other side sends.
package version

import (
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/stricter"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

// Agree gives the version two servers use: the older of own and theirs, when theirs is at or above floor. An empty
// or unreadable theirs, or one below floor, is refused with a Refusal wrapping cryptojob.ErrBelowFloor whose
// sentence names both versions and says to update the older server. The caller logs the same sentence when it is
// the sender that is refused.
func Agree(own, floor suite.Version, theirs string) (suite.Version, error) {
	sent, err := suite.ParseVersion(theirs)
	if err != nil || sent.Less(floor) {
		shown := theirs
		if shown == "" {
			shown = "none"
		}
		return suite.Version{}, &cryptojob.Refusal{
			Job: suite.JobSignRequest, Err: cryptojob.ErrBelowFloor,
			Reason: fmt.Sprintf("the other server speaks crypto suite %s, below this server's floor %s "+
				"(this server speaks %s); update the older server", shown, floor, own),
		}
	}
	if sent.Less(own) {
		return sent, nil
	}
	return own, nil
}

// Floor is the higher of the suite's release floor and the customer's stricter floor. A nil setting, or one with no
// floor, leaves the release floor.
func Floor(s *suite.Suite, strict *stricter.Setting) suite.Version {
	if strict != nil && strict.Floor != nil && s.Floor.Less(*strict.Floor) {
		return *strict.Floor
	}
	return s.Floor
}
