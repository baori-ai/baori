package gate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/sources"
)

// The ledger lives in releases/gate.json under BAORI_CONNECTOR_DIR and keeps at most keepAdmitted releases.
const (
	ledgerFolder = "releases"
	ledgerFile   = "gate.json"
	keepAdmitted = 100
)

// Admitted is one release the gate let run: its digest, the digest of its source archive, the environment, its
// sequence, whether a production approval statement named it, the image digests of its targets and the image the
// server builder made from its source. It holds no key, name or reach value.
type Admitted struct {
	Digest             string   `json:"digest"`
	SourceDigest       string   `json:"source_digest,omitempty"`
	Environment        string   `json:"environment"`
	Sequence           int64    `json:"sequence"`
	ProductionApproved bool     `json:"production_approved,omitempty"`
	Targets            []string `json:"targets,omitempty"`
	Built              string   `json:"built,omitempty"`
}

// train is the production approval statement in force: its production sequence, the digest of its payload, the
// releases it names in order and the index of the next one to run.
type train struct {
	Sequence  int64    `json:"sequence"`
	Statement string   `json:"statement,omitempty"`
	Releases  []string `json:"releases,omitempty"`
	Next      int      `json:"next"`
}

// record is what the ledger keeps: the admitted releases, the head of this server's release chain (its sequence,
// digest and the sequence of the policy it named), the production train and the last verified-when-live result.
type record struct {
	Releases       []Admitted        `json:"releases"`
	LastSequence   int64             `json:"last_sequence"`
	LastDigest     string            `json:"last_digest,omitempty"`
	PolicySequence int64             `json:"policy_sequence"`
	Production     train             `json:"production"`
	Live           *egret.LiveResult `json:"live,omitempty"`
}

// Ledger is the gate's own state on the server's state volume, written whole to a temporary file and renamed, so a
// restart never forgets the release chain head or the production sequence and a replay stays refused.
type Ledger struct {
	path string
	mu   sync.Mutex
	rec  record
}

// OpenLedger opens releases/gate.json under the connector's state folder, creating the folder. A folder or file that
// cannot be read or written refuses with state-not-writable.
func OpenLedger(stateDir string) (*Ledger, error) {
	folder := filepath.Join(stateDir, ledgerFolder)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return nil, fmt.Errorf("making %s writable by the connector, then starting it again: %w", folder,
			chain.Refuse(chain.CodeStateNotWritable))
	}
	ledger := &Ledger{path: filepath.Join(folder, ledgerFile)}
	raw, err := os.ReadFile(ledger.path)
	if errors.Is(err, fs.ErrNotExist) {
		return ledger, nil
	}
	if err != nil || json.Unmarshal(raw, &ledger.rec) != nil {
		return nil, fmt.Errorf("reading %s; restore it from a backup or remove it, then start again: %w",
			ledger.path, chain.Refuse(chain.CodeStateNotWritable))
	}
	return ledger, nil
}

func (l *Ledger) load() record {
	l.mu.Lock()
	defer l.mu.Unlock()
	return cloneRecord(l.rec)
}

func (l *Ledger) commit(next record) error {
	raw, err := json.Marshal(next)
	if err != nil {
		return fmt.Errorf("encoding the release ledger: %w", err)
	}
	temp := l.path + ".tmp"
	if err := os.WriteFile(temp, raw, 0o600); err != nil {
		return fmt.Errorf("writing the release ledger: %w", chain.Refuse(chain.CodeStateNotWritable))
	}
	if err := os.Rename(temp, l.path); err != nil {
		return fmt.Errorf("renaming the release ledger: %w", chain.Refuse(chain.CodeStateNotWritable))
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.rec = cloneRecord(next)
	return nil
}

// Releases lists every admitted release for the retention sweep (sources.Catalog).
func (l *Ledger) Releases() ([]sources.Release, error) {
	rec := l.load()
	out := make([]sources.Release, 0, len(rec.Releases))
	for _, one := range rec.Releases {
		out = append(out, sources.Release{
			Digest: one.Digest, SourceDigest: one.SourceDigest, Environment: one.Environment,
			Sequence: one.Sequence, ProductionApproved: one.ProductionApproved,
		})
	}
	return out, nil
}

// Live is the last verified-when-live result, for observe.Observer.Live; nil before the first build.
func (l *Ledger) Live(_ context.Context) *egret.LiveResult {
	rec := l.load()
	if rec.Live == nil {
		return nil
	}
	live := *rec.Live
	return &live
}

// ImageOf is the image an admitted release may run (egret.ReleaseImages): for an image target the desired image
// digest when the release lists it among its targets, for a source target the image the server builder made. A
// release the gate has not admitted runs nothing.
func (l *Ledger) ImageOf(desired egret.DesiredState) (string, bool) {
	rec := l.load()
	index := slices.IndexFunc(rec.Releases, func(one Admitted) bool {
		return one.Digest == desired.ReleaseDigest && one.Environment == desired.Environment
	})
	if index < 0 {
		return "", false
	}
	admitted := rec.Releases[index]
	if desired.ImageDigest != "" {
		return desired.ImageDigest, slices.Contains(admitted.Targets, desired.ImageDigest)
	}
	return admitted.Built, admitted.Built != ""
}

func (r record) with(admitted Admitted) record {
	next := cloneRecord(r)
	next.Releases = slices.DeleteFunc(next.Releases, func(one Admitted) bool {
		return one.Digest == admitted.Digest && one.Environment == admitted.Environment
	})
	next.Releases = append(next.Releases, admitted)
	if len(next.Releases) > keepAdmitted {
		next.Releases = next.Releases[len(next.Releases)-keepAdmitted:]
	}
	return next
}

func cloneRecord(r record) record {
	out := r
	out.Releases = make([]Admitted, 0, len(r.Releases))
	for _, one := range r.Releases {
		copied := one
		copied.Targets = slices.Clone(one.Targets)
		out.Releases = append(out.Releases, copied)
	}
	out.Production.Releases = slices.Clone(r.Production.Releases)
	if r.Live != nil {
		live := *r.Live
		out.Live = &live
	}
	return out
}
