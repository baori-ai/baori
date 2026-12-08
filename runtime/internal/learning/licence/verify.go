package licence

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/twolock"
	"github.com/baori-ai/baori/runtime/internal/dsse"
)

// readers is the compiled reader contracts, built once.
var readers = sync.OnceValues(func() (*contract.Checker, error) { //nolint:gochecknoglobals // compiled once
	return contract.New(contract.Reader)
})

// Verify checks a licence envelope for a store agent at now and judges it. A licence is long-lived, so the envelope
// must carry the licence payload type and both locks of that agent's own Eliyce licence key generation from keys,
// each valid, by the two-lock rule (FR-49): one valid lock, whatever the envelope says it needs, is refused. Its
// payload must read as the licence contract and name that generation. Anything that does not check fails closed.
func Verify(keys KeyFile, agent string, envelope []byte, now time.Time) Verdict {
	doc, reason := keys.opened(agent, envelope, now)
	if reason != "" {
		return refused(reason)
	}
	return Judge(doc, agent, now)
}

// opened checks the envelope's two locks under the agent's key generation and reads the licence, which must name
// that generation. It gives the reason it refused, or none.
func (f KeyFile) opened(agent string, envelope []byte, now time.Time) (contract.Licence, string) {
	keys, id, ok := f.locks(agent)
	if !ok {
		return contract.Licence{}, ReasonKeyUnset
	}
	payload, _, err := twolock.OpenEnvelope(keys, envelope, string(dsse.PayloadTypeLicence), now)
	if err != nil {
		return contract.Licence{}, ReasonUnsigned
	}
	doc, ok := readLicence(payload)
	switch {
	case !ok:
		return contract.Licence{}, ReasonShape
	case string(doc.KeyID) != id:
		return contract.Licence{}, ReasonUnsigned
	}
	return doc, ""
}

// readLicence reads a verified payload as the licence reader contract.
func readLicence(payload []byte) (contract.Licence, bool) {
	var doc contract.Licence
	checker, err := readers()
	if err != nil || checker.CheckBytes("licence", "", payload) != nil || json.Unmarshal(payload, &doc) != nil {
		return contract.Licence{}, false
	}
	return doc, true
}
