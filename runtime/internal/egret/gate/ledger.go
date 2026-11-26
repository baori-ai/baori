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
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/egret/sources"
)

// The ledger lives in releases/gate.json under BAORI_CONNECTOR_DIR and keeps at most keepAdmitted releases. The
// marker releases/held says this server once held a trust policy, so the chain stays on for good.
const (
	ledgerFolder = "releases"
	ledgerFile   = "gate.json"
	heldMarker   = "held"
	keepAdmitted = 100
)

// Admitted is one release the gate let run: its digest, the digest of its source archive, the environment, its
// sequence, whether a production approval statement named it, the image digests of its targets and the image the
// server builder made from its source. It holds no key, name or reach value.
type Admitted struct {
	Digest             string           `json:"digest"`
	SourceDigest       string           `json:"source_digest,omitempty"`
	Environment        string           `json:"environment"`
	Sequence           int64            `json:"sequence"`
	ProductionApproved bool             `json:"production_approved,omitempty"`
	Targets            []string         `json:"targets,omitempty"`
	Built              string           `json:"built,omitempty"`
	Signer             seams.SignerKind `json:"signer"`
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
// digest and the sequence of the policy it named), the production train, the last verified-when-live result and the
// production release an approval is still pending on.
type record struct {
	Releases       []Admitted        `json:"releases"`
	Pending        *Admitted         `json:"pending,omitempty"`
	LastSequence   int64             `json:"last_sequence"`
	LastDigest     string            `json:"last_digest,omitempty"`
	PolicySequence int64             `json:"policy_sequence"`
	Production     train             `json:"production"`
	Live           *egret.LiveResult `json:"live,omitempty"`
}

// Ledger is the gate's own state on the server's state volume, written whole to a temporary file and renamed, so a
// restart never forgets the release chain head or the production sequence and a replay stays refused.
type Ledger struct {
	path   string
	marker string
	mu     sync.Mutex
	rec    record
}

// OpenLedger opens releases/gate.json under the connector's state folder, creating the folder. A folder or file that
// cannot be read or written refuses with state-not-writable.
func OpenLedger(stateDir string) (*Ledger, error) {
	folder := filepath.Join(stateDir, ledgerFolder)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return nil, fmt.Errorf("making %s writable by the connector, then starting it again: %w", folder,
			chain.Refuse(chain.CodeStateNotWritable))
	}
	ledger := &Ledger{path: filepath.Join(folder, ledgerFile), marker: filepath.Join(folder, heldMarker)}
	raw, err := os.ReadFile(ledger.path)
	if errors.Is(err, fs.ErrNotExist) && !exists(ledger.marker) {
		return ledger, nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s is gone while this server holds a trust policy, so its replay guards would start "+
			"over; restore it from a backup, then start the connector again: %w", ledger.path,
			chain.Refuse(chain.CodeStateNotWritable))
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

// Latch records that this server holds a trust policy: the ledger is written once and the held marker made, each
// synced to disk. From then on Latched is true even if the policies folder empties, so the chain never falls back to
// the single BAORI_IMAGE_KEY check.
func (l *Ledger) Latch() error {
	if exists(l.marker) {
		return nil
	}
	if !exists(l.path) {
		if err := l.commit(l.load()); err != nil {
			return err
		}
	}
	if err := writeSynced(l.marker, nil); err != nil {
		return fmt.Errorf("writing %s: %w", l.marker, chain.Refuse(chain.CodeStateNotWritable))
	}
	return nil
}

// Latched reports whether this server ever held a trust policy: the held marker or the ledger is on the state volume,
// or either cannot be checked, so the chain fails closed.
func (l *Ledger) Latched() bool {
	return exists(l.marker) || exists(l.path)
}

func (l *Ledger) commit(next record) error {
	raw, err := json.Marshal(next)
	if err != nil {
		return fmt.Errorf("encoding the release ledger: %w", err)
	}
	temp := l.path + ".tmp"
	if err := writeSynced(temp, raw); err != nil {
		return fmt.Errorf("writing the release ledger: %w", chain.Refuse(chain.CodeStateNotWritable))
	}
	if err := os.Rename(temp, l.path); err != nil {
		return fmt.Errorf("renaming the release ledger: %w", chain.Refuse(chain.CodeStateNotWritable))
	}
	if err := syncFolder(filepath.Dir(l.path)); err != nil {
		return fmt.Errorf("syncing the release ledger: %w", chain.Refuse(chain.CodeStateNotWritable))
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.rec = cloneRecord(next)
	return nil
}

// writeSynced writes a file and syncs it to disk before closing it.
func writeSynced(path string, raw []byte) error {
	file, err := os.OpenFile(filepath.Clean(path), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(raw)
	if err == nil {
		err = file.Sync()
	}
	return errors.Join(err, file.Close())
}

// syncFolder syncs a folder, so a rename in it survives a crash.
func syncFolder(path string) error {
	folder, err := os.Open(filepath.Clean(path))
	if err != nil {
		return err
	}
	return errors.Join(folder.Sync(), folder.Close())
}

// exists reports whether a path is there; a path that cannot be checked counts as there.
func exists(path string) bool {
	_, err := os.Stat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

// Releases lists every admitted release for the retention sweep (sources.Catalog). The release each environment
// admitted last is the one it runs now (Serving), and the production release an approval is still pending on is
// listed too (AwaitingApproval), so retention never removes either.
func (l *Ledger) Releases() ([]sources.Release, error) {
	rec := l.load()
	out := make([]sources.Release, 0, len(rec.Releases)+1)
	serving := map[string]int{}
	for _, one := range rec.Releases {
		serving[one.Environment] = len(out)
		out = append(out, catalogued(one))
	}
	for _, index := range serving {
		out[index].Serving = true
	}
	if rec.Pending != nil {
		index := slices.IndexFunc(out, func(one sources.Release) bool {
			return one.Digest == rec.Pending.Digest && one.Environment == rec.Pending.Environment
		})
		if index < 0 {
			index = len(out)
			out = append(out, catalogued(*rec.Pending))
		}
		out[index].AwaitingApproval = true
	}
	return out, nil
}

func catalogued(one Admitted) sources.Release {
	return sources.Release{
		Digest: one.Digest, SourceDigest: one.SourceDigest, Environment: one.Environment, Sequence: one.Sequence,
		ProductionApproved: one.ProductionApproved, PersonSigned: one.Signer == seams.SignerPerson,
	}
}

// pend records the production release an approval is still pending on, replacing the one before; the same release
// again writes nothing. A ledger that cannot be written keeps the earlier record: the refusal stands either way.
func (l *Ledger) pend(waiting Admitted) {
	rec := l.load()
	if rec.Pending != nil && rec.Pending.Digest == waiting.Digest && rec.Pending.Environment == waiting.Environment {
		return
	}
	rec.Pending = &waiting
	_ = l.commit(rec)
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
	if next.Pending != nil && next.Pending.Digest == admitted.Digest && next.Pending.Environment == admitted.Environment {
		next.Pending = nil
	}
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
	if r.Pending != nil {
		pending := *r.Pending
		pending.Targets = slices.Clone(r.Pending.Targets)
		out.Pending = &pending
	}
	if r.Live != nil {
		live := *r.Live
		out.Live = &live
	}
	return out
}

// admittedSince is AdmittedSince: the last release a person signed for the environment, followed by every release
// admitted after it, oldest first. With no person-signed release kept, it is every release of the environment.
func (l *Ledger) admittedSince(environment string) ([]Admitted, error) {
	rec := l.load()
	var mine []Admitted
	for _, one := range rec.Releases {
		if one.Environment == environment {
			mine = append(mine, one)
		}
	}
	start := 0
	for i, one := range mine {
		if one.Signer == seams.SignerPerson {
			start = i
		}
	}
	return mine[start:], nil
}

// signerKind is the signer kind an admitted release records (AF-D109): CI when a CI identity signed it, a person when
// a presence key of the current policy did, the test key otherwise. A release whose signers cannot be read records
// none. The gate sets Admitted.Signer from it once the release runs.
func (g *Gate) signerKind(rel releaseDoc, pols policies) seams.SignerKind {
	signed, err := g.anySigner(rel, pols)
	if err != nil {
		return ""
	}
	return KindOf(pols.current.Policy, signed.keys, len(signed.ciKeys) > 0 || signed.keyless)
}
