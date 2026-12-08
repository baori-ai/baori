package transit

import (
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// agreementsFile is the file in the guard state folder that keeps the last agreement of each destination.
const agreementsFile = "transit-agreements.json"

// postQuantum tells the key exchanges that carry a post-quantum part.
func postQuantum(id tls.CurveID) bool {
	return id == tls.X25519MLKEM768 || id == tls.SecP256r1MLKEM768 || id == tls.SecP384r1MLKEM1024 ||
		id == tls.MLKEM1024
}

// stored is an agreement as the agreements file keeps it.
type stored struct {
	Destination string    `json:"destination"`
	Class       Class     `json:"class"`
	TLSVersion  string    `json:"tlsVersion"`
	KeyExchange string    `json:"keyExchange,omitempty"`
	PostQuantum bool      `json:"postQuantum"`
	At          time.Time `json:"at"`
}

// Observe reads what one connection really agreed from its connection state: the TLS version and the key exchange,
// never a key or a certificate. An unknown class is recorded as a vendor one.
func Observe(dest string, class Class, cs tls.ConnectionState, now time.Time) Agreement {
	if class != ClassBaori {
		class = ClassVendor
	}
	agreement := Agreement{
		Destination: dest, Class: class, TLSVersion: tls.VersionName(cs.Version), At: now.UTC(),
		PostQuantum: cs.Version >= tls.VersionTLS13 && postQuantum(cs.CurveID),
	}
	if cs.CurveID != 0 {
		agreement.KeyExchange = cs.CurveID.String()
	}
	return agreement
}

// Summary is the agreement in the words the crypto report shows, such as "TLS 1.2, no post-quantum" or
// "TLS 1.3, post-quantum (X25519MLKEM768)".
func (a Agreement) Summary() string {
	if a.PostQuantum {
		return fmt.Sprintf("%s, post-quantum (%s)", a.TLSVersion, a.KeyExchange)
	}
	return a.TLSVersion + ", no post-quantum"
}

// Watch makes a client TLS setting record what each of its connections agreed, once the server's certificate has
// passed the normal check: the destination is the server name, the class the one the caller declares, and a nil
// recorder is the process's shared one, read at each connection. Any check the
// setting already had still runs first. It changes nothing else in the setting, and returns a copy.
func Watch(c *tls.Config, class Class, r Recorder) *tls.Config {
	watched := c.Clone()
	if watched == nil {
		watched = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	earlier := watched.VerifyConnection
	watched.VerifyConnection = func(cs tls.ConnectionState) error {
		if earlier != nil {
			if err := earlier(cs); err != nil {
				return err
			}
		}
		into := r
		if into == nil {
			into = Shared()
		}
		into.Record(Observe(cs.ServerName, class, cs, time.Now()))
		return nil
	}
	return watched
}

// FileRecorder keeps the last agreement of each destination in memory and, when it has a folder, in one file there,
// which the crypto report reads. The file is written only when what a destination agreed changes.
type FileRecorder struct {
	dir     string
	mu      sync.Mutex
	latest  map[string]Agreement
	written error
}

// NewFileRecorder records into the folder; an empty folder keeps agreements in memory only.
func NewFileRecorder(dir string) *FileRecorder {
	return &FileRecorder{dir: dir, latest: map[string]Agreement{}}
}

func keyOf(a Agreement) string {
	return string(a.Class) + " " + a.Destination
}

// Record keeps the agreement as the destination's latest.
func (r *FileRecorder) Record(a Agreement) {
	r.mu.Lock()
	defer r.mu.Unlock()
	before, seen := r.latest[keyOf(a)]
	r.latest[keyOf(a)] = a
	if r.dir == "" || (seen && before.Summary() == a.Summary() && before.KeyExchange == a.KeyExchange) {
		return
	}
	r.written = r.write()
}

func (r *FileRecorder) path() string {
	return filepath.Join(r.dir, agreementsFile)
}

// write merges the memory into the file, so agreements another process recorded stay, and replaces it whole.
func (r *FileRecorder) write() error {
	kept, err := r.read()
	if err != nil {
		return err
	}
	merged := merge(kept, r.latest)
	records := make([]stored, len(merged))
	for i, a := range merged {
		records[i] = stored(a)
	}
	body, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		return fmt.Errorf("transit: the agreements do not encode: %w", err)
	}
	temporary, err := os.CreateTemp(r.dir, agreementsFile+".*")
	if err != nil {
		return fmt.Errorf("transit: the agreements file cannot be written in %s: %w", r.dir, err)
	}
	_, err = temporary.Write(body)
	err = errors.Join(err, temporary.Close())
	if err == nil {
		err = os.Rename(temporary.Name(), r.path())
	}
	if err != nil {
		_ = os.Remove(temporary.Name())
		return fmt.Errorf("transit: the agreements file cannot be written in %s: %w", r.dir, err)
	}
	return nil
}

func (r *FileRecorder) read() ([]Agreement, error) {
	if r.dir == "" {
		return nil, nil
	}
	body, err := os.ReadFile(r.path())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("transit: the agreements file cannot be read: %w", err)
	}
	var records []stored
	if err := json.Unmarshal(body, &records); err != nil {
		return nil, fmt.Errorf("transit: the agreements file %s is not valid; delete it to start a new one: %w",
			r.path(), err)
	}
	list := make([]Agreement, len(records))
	for i, record := range records {
		list[i] = Agreement(record)
	}
	return list, nil
}

// merge lays the memory over the stored agreements, the newer one winning, sorted by destination then class.
func merge(kept []Agreement, latest map[string]Agreement) []Agreement {
	all := map[string]Agreement{}
	for _, a := range kept {
		all[keyOf(a)] = a
	}
	for key, a := range latest {
		if kept, ok := all[key]; !ok || !a.At.Before(kept.At) {
			all[key] = a
		}
	}
	list := make([]Agreement, 0, len(all))
	for _, a := range all {
		list = append(list, a)
	}
	slices.SortFunc(list, func(x, y Agreement) int {
		if c := strings.Compare(x.Destination, y.Destination); c != 0 {
			return c
		}
		return strings.Compare(string(x.Class), string(y.Class))
	})
	return list
}

// List is the last agreement of each destination, from the folder's file and this process, sorted by destination. It
// also returns the error of the last write that failed, with the agreements still listed.
func (r *FileRecorder) List() ([]Agreement, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	kept, err := r.read()
	return merge(kept, r.latest), errors.Join(err, r.written)
}

var (
	sharedMu sync.RWMutex                       //nolint:gochecknoglobals // guards shared
	shared   Recorder     = NewFileRecorder("") //nolint:gochecknoglobals // the process's recorder
)

// Shared is the recorder of this process, which every connection with no recorder of its own records into. It
// keeps agreements in memory until start-up sets a recorder on the state folder with SetShared.
func Shared() Recorder {
	sharedMu.RLock()
	defer sharedMu.RUnlock()
	return shared
}

// SetShared sets the recorder of this process; nil puts back one in memory.
func SetShared(r Recorder) {
	if r == nil {
		r = NewFileRecorder("")
	}
	sharedMu.Lock()
	defer sharedMu.Unlock()
	shared = r
}
