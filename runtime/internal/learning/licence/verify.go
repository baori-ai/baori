package licence

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
)

// readers is the compiled reader contracts, built once.
var readers = sync.OnceValues(func() (*contract.Checker, error) { //nolint:gochecknoglobals // compiled once
	return contract.New(contract.Reader)
})

// Verify checks a licence envelope for a store agent at now and judges it. The envelope must carry the licence
// payload type and a signature under that agent's own Eliyce licence key from keys; its payload must read as the
// licence contract and name that key. Anything that does not check fails closed. The key has already been checked to
// fit its scheme; a set that still does not build is nil and trusts no key.
func Verify(keys KeyFile, agent string, envelope []byte, now time.Time) Verdict {
	key, ok := keys.key(agent)
	if !ok {
		return refused(ReasonKeyUnset)
	}
	set, _ := dsse.NewKeySet(key)
	payload, err := dsse.NewVerifier(set).Verify(envelope, dsse.PayloadTypeLicence)
	if err != nil {
		return refused(ReasonUnsigned)
	}
	doc, ok := readLicence(payload)
	switch {
	case !ok:
		return refused(ReasonShape)
	case string(doc.KeyID) != key.ID:
		return refused(ReasonUnsigned)
	}
	return Judge(doc, agent, now)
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
