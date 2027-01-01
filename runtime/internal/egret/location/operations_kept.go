package location

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// The folders the operations route keeps its records in, under the connector's folder, and how long an outcome is
// kept.
const (
	outcomeFolder = "gate-outcomes"
	orderFolder   = "gate-order"
	outcomeLives  = 24 * time.Hour
)

// errNoGateFolder refuses to keep a record when no folder is named, so a record is never written where the connector
// happened to start.
var errNoGateFolder = errors.New("location: the gate has no folder to keep its records in")

// outcome is what one idempotency key did: the wish it named and the answer it got. It holds no key and no driver text.
type outcome struct {
	At     time.Time                          `json:"at"`
	Wish   string                             `json:"wish"`
	Answer contract.GateUploadOperationAnswer `json:"answer"`
}

// gateRecords keeps, across restarts, the outcome of each idempotency key for 24 hours and, for each environment, when
// the request last applied to each setting was signed. Every file is 0600 and named by a digest.
type gateRecords struct {
	dir string
	mu  sync.Mutex
}

// outcomeOf gives the outcome a key was answered with in the last 24 hours. A record that does not read is an error, so
// a wish that may have been done is never done again for it.
func (g *gateRecords) outcomeOf(key string, now time.Time) (outcome, bool, error) {
	var kept outcome
	found, err := g.read(outcomeFolder, key, &kept)
	if err != nil || !found || now.Sub(kept.At) >= outcomeLives {
		return outcome{}, false, err
	}
	return kept, true, nil
}

// keep keeps the outcome of a key and removes those older than 24 hours.
func (g *gateRecords) keep(key string, kept outcome) error {
	g.prune(kept.At)
	return g.write(outcomeFolder, key, kept)
}

// applied gives when each setting of an environment was last asked, by operation.
func (g *gateRecords) applied(environment string) (map[string]time.Time, error) {
	last := map[string]time.Time{}
	_, err := g.read(orderFolder, environment, &last)
	if last == nil {
		last = map[string]time.Time{}
	}
	return last, err
}

func (g *gateRecords) setApplied(environment string, last map[string]time.Time) error {
	return g.write(orderFolder, environment, last)
}

func (g *gateRecords) read(folder, key string, into any) (bool, error) {
	if g.dir == "" {
		return false, errNoGateFolder
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	raw, err := os.ReadFile(filepath.Join(g.dir, folder, key)) //nolint:gosec // a digest-named file
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, into)
	}
	return err == nil, err
}

func (g *gateRecords) write(folder, key string, value any) error {
	if g.dir == "" {
		return errNoGateFolder
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return writeKept(filepath.Join(g.dir, folder, key), raw)
}

// prune removes the outcomes kept for longer than 24 hours, by the time their file was written.
func (g *gateRecords) prune(now time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	folder := filepath.Join(g.dir, outcomeFolder)
	entries, err := os.ReadDir(folder)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if info, err := entry.Info(); err == nil && now.Sub(info.ModTime()) >= outcomeLives {
			_ = os.Remove(filepath.Join(folder, entry.Name()))
		}
	}
}

// ordered are the operations that set one thing, so a request signed before the one last applied is out of date.
func ordered(operation string) bool {
	return slices.Contains([]string{OpSleepSet, OpLifecycleSet, OpStopRelease, OpStopRaise}, operation)
}

// inOrder refuses a request signed before the one last applied to the same setting, and a release signed before the
// last raise, then notes this one. A raise is never refused as old and is noted at the time it arrived, so a release
// must have been signed after it. A note that cannot be kept stops everything but a raise.
func (g *gateRecords) inOrder(environment, operation string, issued, now time.Time) string {
	if !ordered(operation) {
		return ""
	}
	raise := operation == OpStopRaise
	last, err := g.applied(environment)
	if err != nil && !raise {
		return chain.CodeStateNotWritable
	}
	if raise {
		issued = now.Truncate(time.Second)
	} else if issued.Before(last[operation]) || (operation == OpStopRelease && issued.Before(last[OpStopRaise])) {
		return chain.CodeGateRequestOld
	}
	last[operation] = issued
	if g.setApplied(environment, last) != nil && !raise {
		return chain.CodeStateNotWritable
	}
	return ""
}

// eventGateOperation is the audit event of the operations route.
const eventGateOperation = "gate-operation"

// The outcomes an operation's audit line names. An operation that reaches the cloud has two lines: asked before its
// effect, so nothing is done that is on no record, and its end before the answer. A refusal has one.
const (
	auditAsked   = "asked"
	auditRefused = "refused"
	auditFailed  = "failed"
	auditPartly  = "partly-done"
)

// OperationRecord is one audit line of a gate operation: what was asked where, whose key signed, the digest of the
// signed request and how it ended. It holds no key material, ARN, driver text or run content.
type OperationRecord struct {
	At          time.Time  `json:"at"`
	Event       string     `json:"event"`
	Operation   string     `json:"operation"`
	Server      string     `json:"server,omitempty"`
	Location    string     `json:"location,omitempty"`
	Environment string     `json:"environment,omitempty"`
	Signer      SignerKind `json:"signer"`
	KeyID       string     `json:"key_id,omitempty"`
	Person      string     `json:"person,omitempty"`
	Digest      string     `json:"digest"`
	Code        string     `json:"code,omitempty"`
	Outcome     string     `json:"outcome"`
}

// Operation appends one gate operation as a single line, in UTC. With no log it is an error, as the gate does nothing
// that is on no record.
func (a *AuditLog) Operation(record OperationRecord) error {
	if a == nil || a.W == nil {
		return errors.New("location: the gate has no audit log")
	}
	record.At, record.Event = record.At.UTC(), eventGateOperation
	return chain.WriteLine(&a.mu, a.W, record, "a gate operation record")
}

// auditName is an operation's name as the audit keeps it: a name the gate does not offer is cut short.
func auditName(operation string) string {
	const longest = 64
	if len(operation) > longest {
		return operation[:longest]
	}
	return operation
}

// key is what the outcome of the request is kept under: the location, whose key signed, and the idempotency key.
func (c *asked) key() string { return keyOf(c.location, string(c.who.kind), c.doc.IdempotencyKey) }

// lock names what one request holds while it is checked and done: the environment, or the gate's access.
func (c *asked) lock() string {
	if c.environment == "" {
		return keyOf("access")
	}
	return c.lockOf()
}

// lockOf names the lock of the environment the attachment names.
func (c *asked) lockOf() string {
	return keyOf("environment", c.attachment.LocationID, c.attachment.EnvironmentID)
}

// wish is what an idempotency key names: the operation, the environment and the values.
func (c *asked) wish() string {
	values, _ := json.Marshal(c.doc.Values)
	return keyOf(c.operation, c.environment, string(values))
}

// kept gives the answer this idempotency key got in the last 24 hours, under the digest of this request. A read runs
// again, and so does an operation on Egret's access, which keeps its own record. A key used for another wish is
// refused.
func (h *operations) kept(c *asked, key string) (*contract.GateUploadOperationAnswer, string) {
	was, found, err := h.records.outcomeOf(key, h.o.Now())
	switch {
	case err != nil && c.operation != OpStopRaise:
		return nil, chain.CodeStateNotWritable
	case !found:
		return nil, ""
	case was.Wish != c.wish():
		return nil, chain.CodeGateIdempotencyMismatch
	case c.operation == OpPinnedRead, c.environment == "":
		return nil, ""
	}
	answer := was.Answer
	answer.RequestDigest = contract.Digest(c.digest)
	return &answer, ""
}

func kept(at time.Time, c *asked, answer contract.GateUploadOperationAnswer) outcome {
	return outcome{At: at, Wish: c.wish(), Answer: answer}
}
