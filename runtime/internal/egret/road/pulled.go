package road

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// pulledFile is the file under the connector folder the pulled releases live in.
const pulledFile = "road-pulled.json"

// PulledMark is what the road keeps of one pull: when it was taken and the digest of the signed pull request.
type PulledMark struct {
	PulledAt      time.Time `json:"pulled_at"`
	RequestDigest string    `json:"pull_request_digest"`
}

// Pulled keeps the releases a person pulled, per environment. Pulled is final: a mark is never removed, and it is kept
// apart from the approved releases, so dropping an old release from the last five never drops its mark. With a Dir it
// lives in a 0600 file there, written by a temporary file and a rename; with none it lives in memory. The pull,
// rollback and approved handlers of one server share one Pulled.
type Pulled struct {
	Dir  string
	mu   sync.Mutex
	held map[string]PulledMark
}

// Of gives the mark of a release of an environment and whether it was pulled. An error is a store that cannot be read.
func (p *Pulled) Of(environment, digest string) (PulledMark, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.load(); err != nil {
		return PulledMark{}, false, err
	}
	mark, ok := p.held[environment+"/"+digest]
	return mark, ok, nil
}

// Mark records a release of an environment as pulled and gives the mark held, and true when this call pulled it. A
// release pulled before keeps its first mark.
func (p *Pulled) Mark(environment, digest string, mark PulledMark) (PulledMark, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.load(); err != nil {
		return PulledMark{}, false, err
	}
	key := environment + "/" + digest
	if held, ok := p.held[key]; ok {
		return held, false, nil
	}
	p.held[key] = PulledMark{PulledAt: mark.PulledAt.UTC(), RequestDigest: mark.RequestDigest}
	if err := p.save(); err != nil {
		delete(p.held, key)
		return PulledMark{}, false, err
	}
	return p.held[key], true, nil
}

func (p *Pulled) load() error {
	if p.held != nil {
		return nil
	}
	held := map[string]PulledMark{}
	if p.Dir != "" {
		raw, err := os.ReadFile(filepath.Join(p.Dir, pulledFile))
		switch {
		case errors.Is(err, os.ErrNotExist):
		case err != nil:
			return err
		default:
			if err := json.Unmarshal(raw, &held); err != nil {
				return err
			}
		}
	}
	p.held = held
	return nil
}

func (p *Pulled) save() error {
	if p.Dir == "" {
		return nil
	}
	raw, err := json.Marshal(p.held)
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(p.Dir, pulledFile), raw)
}
