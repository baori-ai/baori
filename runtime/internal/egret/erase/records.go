package erase

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
)

// keptReceipts bounds how many receipts the server keeps for a repeated request; the oldest go first.
const keptReceipts = 1024

// Records keeps what this server erased: each request's receipt by the request's digest (its nonce and the whole
// payload), so only the same request sent again answers the same receipt, and each nonce with the digest of the request
// that used it until the request can no longer be used, so another request with the same nonce is a replay. With a
// Path they are kept in a 0600 file as well, so a restart answers the same. A receipt names no person, so keeping it
// keeps nothing a later erase would have to reach.
type Records struct {
	Path string

	mu     sync.Mutex
	loaded bool
	held   recordsFile
}

// recordsFile is the Records file.
type recordsFile struct {
	Receipts map[string]contract.EraseReceipt `json:"receipts"`
	Nonces   map[string]heldNonce             `json:"nonces"`
}

// heldNonce is one used nonce: the digest of the request that used it and until when it is held.
type heldNonce struct {
	Request string    `json:"request"`
	Until   time.Time `json:"until"`
}

// Receipt gives the receipt of a request that already ran, by the request's digest.
func (r *Records) Receipt(request string) (contract.EraseReceipt, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.load(); err != nil {
		return contract.EraseReceipt{}, false, err
	}
	receipt, ok := r.held.Receipts[request]
	return receipt, ok, nil
}

// Take holds a nonce for a request, by its digest, until it can no longer be used; false is a replay, the nonce held
// for another request.
func (r *Records) Take(nonce, request string, until, now time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.load(); err != nil {
		return false, err
	}
	for held, entry := range r.held.Nonces {
		if now.After(entry.Until) {
			delete(r.held.Nonces, held)
		}
	}
	if entry, used := r.held.Nonces[nonce]; used && entry.Request != request {
		return false, nil
	}
	r.held.Nonces[nonce] = heldNonce{Request: request, Until: until}
	return true, r.save()
}

// Keep keeps a receipt by the request's digest, dropping the oldest beyond keptReceipts.
func (r *Records) Keep(request string, receipt contract.EraseReceipt) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.load(); err != nil {
		return err
	}
	r.held.Receipts[request] = receipt
	if len(r.held.Receipts) > keptReceipts {
		refs := make([]string, 0, len(r.held.Receipts))
		for ref := range r.held.Receipts {
			refs = append(refs, ref)
		}
		slices.SortFunc(refs, func(a, b string) int {
			return compareTimes(r.held.Receipts[a].ErasedAt, r.held.Receipts[b].ErasedAt)
		})
		for _, ref := range refs[:len(refs)-keptReceipts] {
			delete(r.held.Receipts, ref)
		}
	}
	return r.save()
}

func compareTimes(a, b contract.UtcTime) int {
	at, _ := time.Parse(time.RFC3339Nano, string(a))
	bt, _ := time.Parse(time.RFC3339Nano, string(b))
	return at.Compare(bt)
}

func (r *Records) load() error {
	if r.loaded {
		return nil
	}
	r.held = recordsFile{Receipts: map[string]contract.EraseReceipt{}, Nonces: map[string]heldNonce{}}
	if r.Path != "" {
		raw, err := os.ReadFile(r.Path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return fmt.Errorf("erase: reading the erase records: %w", err)
		case json.Unmarshal(raw, &r.held) != nil:
			return errors.New("erase: the erase records file does not read; move it aside and erase again")
		}
		if r.held.Receipts == nil {
			r.held.Receipts = map[string]contract.EraseReceipt{}
		}
		if r.held.Nonces == nil {
			r.held.Nonces = map[string]heldNonce{}
		}
	}
	r.loaded = true
	return nil
}

// save writes the records to a temporary file and renames it into place, so a reader never sees half. The records
// hold strings and times only, so they always encode.
func (r *Records) save() error {
	if r.Path == "" {
		return nil
	}
	raw, _ := json.Marshal(r.held)
	folder := filepath.Dir(r.Path)
	made := os.MkdirAll(folder, 0o700)
	temp, err := os.CreateTemp(folder, ".erase-records-*")
	if err = errors.Join(made, err); err != nil {
		return fmt.Errorf("erase: keeping the erase records: %w", err)
	}
	defer func() { _ = os.Remove(temp.Name()) }()
	_, err = temp.Write(raw)
	if err = errors.Join(err, temp.Close()); err == nil {
		err = os.Rename(temp.Name(), r.Path)
	}
	if err != nil {
		return fmt.Errorf("erase: keeping the erase records: %w", err)
	}
	return nil
}
