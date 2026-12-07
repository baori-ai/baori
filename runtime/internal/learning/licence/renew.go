package licence

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/dsse"
)

// ErrNotTaken marks a renewed licence that was not taken into the licence folder; match it with errors.Is. Its text
// never carries the licence itself.
var ErrNotTaken = errors.New("the renewed licence was not taken")

// The refusals a renewal gives. Each is plain and carries no part of the licence.
var (
	errNoFolder  = errors.New("no licence folder is set (BAORI_LICENCE_DIR), so a renewed licence has nowhere to go")
	errTooLarge  = errors.New("the renewed licence is too large to be a licence")
	errUnsigned  = errors.New("the renewed licence is not signed by a store agent's Eliyce licence key")
	errNotNewer  = errors.New("the renewed licence is not newer than the licence held, so the held one stays")
	errNotUsable = errors.New("the renewed licence does not run on this guard's clock")
)

// renewing lets one renewal at a time compare with the held licence and replace it.
var renewing sync.Mutex //nolint:gochecknoglobals // one lock over the licence folder of this process

// Renewer takes renewed licences, as Egret relays them on the sync reply, into the licence folder. It takes only a
// licence signed by the store agent's own Eliyce licence key from keys.json, newer than the one held, and writes the
// exact signed bytes: what the guard runs on is never more than the signed document says.
type Renewer struct {
	Keys  KeyFile
	Dir   string
	Clock *Clock
}

// RenewerFrom is the renewer as a guard or connector runs it: the keys compiled in, the licence folder the settings
// name, on the licence clock the run check uses.
func RenewerFrom(env func(string) string, clock *Clock) Renewer {
	return Renewer{Keys: keysOf(env), Dir: FolderFrom(env).Dir, Clock: clock}
}

// Renewed is a licence taken into the folder: the store agent it is for and how it reads now.
type Renewed struct {
	Agent   string
	Verdict Verdict
}

// Renew verifies one licence envelope and writes it as its store agent's licence file, whole or not at all. A licence
// Egret relays but that no store agent's Eliyce key signed, one that is past its end, not yet issued or not a licence,
// and one not newer than the licence held are refused and the folder is left as it was. A closed licence is taken, so
// the store agent stops; a newer open one taken after it lets the agent run again at once, as each check reads the
// folder. A newer licence vouches its issue time to the clock before it is judged, so a clock that read a wrong future
// time comes back (Clock.Vouch).
func (r Renewer) Renew(envelope []byte) (Renewed, error) {
	switch {
	case r.Dir == "":
		return Renewed{}, notTaken(errNoFolder)
	case len(envelope) > maxLicence:
		return Renewed{}, notTaken(errTooLarge)
	}
	agent, doc, ok := r.signed(envelope)
	if !ok {
		return Renewed{}, notTaken(errUnsigned)
	}
	renewing.Lock()
	defer renewing.Unlock()
	if !r.newer(agent, doc) {
		return Renewed{}, notTaken(errNotNewer)
	}
	if at, ok := timesOf(doc); ok && r.Clock != nil {
		r.Clock.Vouch(at.issued)
	}
	verdict := Judge(doc, agent, r.now())
	if !verdict.Run && verdict.Reason != ReasonClosed {
		return Renewed{}, notTaken(errNotUsable)
	}
	if err := writeIn(r.Dir, agent+".json", envelope); err != nil {
		return Renewed{}, notTaken(err)
	}
	return Renewed{Agent: agent, Verdict: verdict}, nil
}

func (r Renewer) now() time.Time {
	if r.Clock == nil {
		return time.Now().UTC()
	}
	return r.Clock.Now()
}

// signed finds the store agent whose own Eliyce licence key signed the envelope, and reads its licence. The licence
// must name that key and that agent.
func (r Renewer) signed(envelope []byte) (string, contract.Licence, bool) {
	agents := r.Keys.StoreAgents()
	slices.Sort(agents)
	for _, agent := range agents {
		if doc, ok := r.Keys.read(agent, envelope); ok && string(doc.StoreAgentID) == agent {
			return agent, doc, true
		}
	}
	return "", contract.Licence{}, false
}

// read verifies the envelope under the agent's own key and reads its licence, which must name that key.
func (f KeyFile) read(agent string, envelope []byte) (contract.Licence, bool) {
	key, ok := f.key(agent)
	if !ok {
		return contract.Licence{}, false
	}
	set, err := dsse.NewKeySet(key)
	if err != nil {
		return contract.Licence{}, false
	}
	payload, err := dsse.NewVerifier(set).Verify(envelope, dsse.PayloadTypeLicence)
	if err != nil {
		return contract.Licence{}, false
	}
	doc, ok := readLicence(payload)
	if !ok || string(doc.KeyID) != key.ID {
		return contract.Licence{}, false
	}
	return doc, true
}

// newer tells whether the licence was issued after the one held. A held file that is missing or no longer verifies
// holds nothing to keep.
func (r Renewer) newer(agent string, doc contract.Licence) bool {
	raw, found, err := Folder{Dir: r.Dir}.Licence(context.Background(), agent)
	if err != nil || !found {
		return true
	}
	held, ok := r.Keys.read(agent, raw)
	if !ok {
		return true
	}
	return utc(string(doc.IssuedAt)).After(utc(string(held.IssuedAt)))
}

func notTaken(err error) error {
	return errors.Join(ErrNotTaken, err)
}
