package cryptowire

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/export"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/report"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/rotation"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// The key export's request shape, as the CLI's crypto:export-keys sends it: the header holds a plain file name, and
// the file is written into <state folder>/crypto/exports only.
const (
	ExportNameHeader    = "x-baori-export-name"
	ExportStatementType = dsse.PayloadTypeCryptoExport
	exportAction        = "crypto.export-keys"
	statementFreshness  = 5 * time.Minute
	maxStatement        = 64 << 10
)

// Inputs is what the report reads from this process; d is the memory store holding the re-lock progress, nil for
// none.
func (w *Wired) Inputs(ctx context.Context, d wire.Driver) report.Inputs {
	vendor, _ := suite.Vendor()
	agreements, _ := w.Recorder.List()
	in := report.Inputs{
		Context: ctx, Suite: w.Suite, Vendor: vendor, EffectiveFloor: w.Floor(), Agreements: agreements,
		Store: w.Store, KeyStore: report.KeyStore{Backend: w.Backend, Persistent: w.Persistent}, Now: w.now(),
	}
	if w.Strict != nil {
		in.StrictFloor, in.RequestLocks = w.Strict.Floor, w.Strict.RequestLocks
	}
	if d != nil {
		if p, err := rotation.LoadProgress(ctx, d); err == nil {
			in.Relock = report.RelockState{Running: p.Running, KeyID: string(p.KeyID)}
		}
	}
	return in
}

// ReportHandler serves GET /api/crypto: the crypto report, read only.
func (w *Wired) ReportHandler(d wire.Driver) http.Handler {
	return report.Handler(func(ctx context.Context) (report.Report, error) { return report.Build(w.Inputs(ctx, d)) })
}

// Presence verifies a presence-signed statement and names who signed it.
type Presence func(statement []byte) (who string, err error)

// statement is the payload the CLI signs: the action, the export file name and when.
type statement struct {
	Action string    `json:"action"`
	Name   string    `json:"name"`
	At     time.Time `json:"at"`
}

// Bound checks the statement's payload names the key export, the file name the server will write and a time within
// five minutes, after presence verified the signature over it, so a statement for one name is never used for another.
func (w *Wired) Bound(name string, verify func(statement []byte) (who string, payload []byte, err error)) Presence {
	return func(raw []byte) (string, error) {
		who, payload, err := verify(raw)
		if err != nil {
			return "", err
		}
		var s statement
		if json.Unmarshal(payload, &s) != nil || s.Action != exportAction || s.Name != name {
			return "", fmt.Errorf("%w: it does not name the key export to %s", ErrStatement, name)
		}
		if age := w.now().Sub(s.At); age > statementFreshness || age < -statementFreshness {
			return "", fmt.Errorf("%w: it was signed more than five minutes ago; run the export again", ErrStatement)
		}
		return who, nil
	}
}

// ExportHandler serves POST /api/crypto/export-keys: the body is the presence-signed statement, the header holds
// the new file's plain name, and the file is written into <state folder>/crypto/exports only. It answers
// {who, keyIds, path}, path being the full path written; a refusal is one sentence and nothing is written.
func (w *Wired) ExportHandler(verify func(statement []byte) (who string, payload []byte, err error)) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		name := r.Header.Get(ExportNameHeader)
		body, err := io.ReadAll(io.LimitReader(r.Body, maxStatement))
		if err != nil {
			answer(rw, http.StatusBadRequest, map[string]any{
				"error": "send the presence-signed statement as the body and the file name in " + ExportNameHeader,
			})
			return
		}
		var ids []cryptojob.KeyID
		var who string
		log := func(event, by string, keyIDs []cryptojob.KeyID) {
			who, ids = by, keyIDs
			w.log.Info(event, slog.String("who", by), slog.Time("at", w.now().UTC()), slog.Any("keyIds", keyIDs))
		}
		path, err := export.Export(r.Context(), w.Store, body, w.Bound(name, verify), w.exports, name, log)
		if err != nil {
			answer(rw, exportStatus(err), map[string]any{"error": err.Error()})
			return
		}
		answer(rw, http.StatusOK, map[string]any{"who": who, "keyIds": idStrings(ids), "path": path})
	})
}

func exportStatus(err error) int {
	switch {
	case errors.Is(err, export.ErrName):
		return http.StatusBadRequest
	case errors.Is(err, export.ErrExists):
		return http.StatusConflict
	case errors.Is(err, export.ErrPresence):
		return http.StatusForbidden
	}
	return http.StatusServiceUnavailable
}

func idStrings(ids []cryptojob.KeyID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, string(id))
	}
	return out
}

func answer(rw http.ResponseWriter, status int, body any) {
	rw.Header().Set("Content-Type", "application/json")
	rw.Header().Set("Cache-Control", "no-store")
	rw.WriteHeader(status)
	_ = json.NewEncoder(rw).Encode(body)
}

// ErrNoPresenceKey refuses an export when no verified policy with a presence key is at hand.
var ErrNoPresenceKey = errors.New("no presence key is in the verified policy")

// PolicyPresence verifies a statement under the strict presence keys of the verified trust policy: a person's own
// key that needs them present to sign. It names that person (or the key's label) and gives the signed payload.
func PolicyPresence(current func() (contract.TrustPolicy, bool)) func([]byte) (string, []byte, error) {
	return func(raw []byte) (string, []byte, error) {
		policy, ok := current()
		if ok {
			policy.Keys = slices.DeleteFunc(slices.Clone(policy.Keys), func(k contract.TrustPolicyKeysItem) bool {
				return !k.Presence
			})
		}
		if !ok || len(policy.Keys) == 0 {
			return "", nil, fmt.Errorf("%w; sign the trust policy with a presence key first", ErrNoPresenceKey)
		}
		for _, k := range policy.Keys {
			one := policy
			one.Keys = []contract.TrustPolicyKeysItem{k}
			keys, err := chain.KeySetOf(one, chain.ScopeStrict)
			if err != nil {
				continue
			}
			if payload, err := dsse.NewVerifier(keys).Verify(raw, ExportStatementType); err == nil {
				return whoOf(policy, string(k.KeyID)), payload, nil
			}
		}
		return "", nil, fmt.Errorf("%w: no strict presence key of the trust policy signed it", ErrStatement)
	}
}

// whoOf names the person a policy key belongs to, else its label, else its key id.
func whoOf(policy contract.TrustPolicy, id string) string {
	for _, k := range policy.Keys {
		if string(k.KeyID) != id {
			continue
		}
		for _, name := range []string{k.Person, k.Label} {
			if name = strings.TrimSpace(name); name != "" {
				return name
			}
		}
	}
	return id
}
