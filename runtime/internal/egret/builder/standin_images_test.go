package builder

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

func (s *standin) usage(w http.ResponseWriter) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dfFails {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	volumes := []any{}
	for name, size := range s.volumes {
		volumes = append(volumes, map[string]any{"Name": name, "UsageData": map[string]any{"Size": size}})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"Volumes": volumes})
}

func (s *standin) build(w http.ResponseWriter, r *http.Request, data []byte) {
	sum := sha256.Sum256(data)
	id := "sha256:" + hex.EncodeToString(sum[:])
	s.mu.Lock()
	s.images[id] = data
	if tag := r.URL.Query().Get("t"); tag != "" {
		s.tags[tag] = id
	}
	s.mu.Unlock()
	encoder := json.NewEncoder(w)
	_ = encoder.Encode(map[string]string{"stream": "Step 1/7"})
	_ = encoder.Encode(map[string]any{"aux": map[string]string{"ID": id}})
}

// refused says whether a call fails: one that stalls fails once its caller gives up.
func (s *standin) refused(r *http.Request, call string) bool {
	if s.stall != "" && strings.HasPrefix(call, s.stall) {
		<-r.Context().Done()
		return true
	}
	return s.fails != "" && strings.HasPrefix(call, s.fails)
}

// image tags an image, or removes one name of it as the engine does without force: the image goes with its last name
// unless a container runs it, which is a 409; an id that other names hold is a 409 too.
func (s *standin) image(w http.ResponseWriter, r *http.Request, parts []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.URL.Query().Has("force") {
		s.forced = true
	}
	if len(parts) > 2 && parts[2] == "tag" {
		s.tags[r.URL.Query().Get("repo")+":"+r.URL.Query().Get("tag")] = parts[1]
		w.WriteHeader(http.StatusCreated)
		return
	}
	w.WriteHeader(s.untag(parts[1]))
}

// untag removes one name, or an image by id, and gives the engine's status.
func (s *standin) untag(ref string) int {
	id, tagged := s.tags[ref]
	if !tagged {
		id = ref
	}
	names := s.names(id)
	last := !tagged || names == 1
	switch {
	case !tagged && s.images[id] == nil:
		return http.StatusNotFound
	case last && s.inUse[id], !tagged && names > 0:
		return http.StatusConflict
	}
	delete(s.tags, ref)
	if last {
		delete(s.images, id)
	}
	return http.StatusOK
}

// names counts the names an image has.
func (s *standin) names(id string) int {
	names := 0
	for _, named := range s.tags {
		if named == id {
			names++
		}
	}
	return names
}

// held reports whether the engine still holds an image.
func (s *standin) held(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.images[id] != nil
}

func (s *standin) has(call string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, one := range s.calls {
		if strings.HasPrefix(one, call) {
			return true
		}
	}
	return false
}

// creates is the create body of the container last made under name, kept after it is removed.
func (s *standin) creates(name string) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.made[name].body
}

func (s *standin) boxEnv(name string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.made[name].env
}

func (s *standin) networkInternal(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.inside[name]
}

func (s *standin) started() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{}, s.starts...)
}

func framed(text string) []byte {
	head := []byte{1, 0, 0, 0, 0, 0, 0, 0}
	binary.BigEndian.PutUint32(head[4:], uint32(len(text))) //nolint:gosec // test logs are small
	return append(head, text...)
}

func tarOf(files map[string]string) []byte {
	var out bytes.Buffer
	tw := tar.NewWriter(&out)
	_ = tw.WriteHeader(&tar.Header{Name: ".baori/", Typeflag: tar.TypeDir, Mode: 0o755})
	for name, body := range files {
		_ = tw.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(body))})
		_, _ = io.WriteString(tw, body)
	}
	_ = tw.Close()
	return out.Bytes()
}

func tarNames(data []byte) []string {
	names := []string{}
	tr := tar.NewReader(bytes.NewReader(data))
	for {
		header, err := tr.Next()
		if err != nil {
			return names
		}
		names = append(names, header.Name)
	}
}

// sources is a stand-in source store holding archives by digest.
type sources struct {
	held map[string][]byte
}

func (s sources) Has(digest string) bool { return s.held[digest] != nil }

func (s sources) Open(digest string) (io.ReadCloser, error) {
	if s.held[digest] == nil {
		return nil, fmt.Errorf("no source %s", digest)
	}
	return io.NopCloser(bytes.NewReader(s.held[digest])), nil
}

func (s sources) Put(context.Context, string, []byte, io.Reader) error { return nil }

func (s sources) Remove(string) error { return nil }

func (s sources) List() ([]chain.SourceEntry, error) {
	entries := []chain.SourceEntry{}
	for digest, body := range s.held {
		entries = append(entries, chain.SourceEntry{Digest: digest, SizeBytes: int64(len(body)), StoredAt: time.Unix(0, 0)})
	}
	return entries, nil
}

// holding makes every container write a valid .baori folder once hold is closed.
func holding(docker *standin) chan struct{} {
	hold := make(chan struct{})
	docker.behave = func(string, []string) outcome {
		does := okOutcome()
		does.hold = hold
		return does
	}
	return hold
}

// buildName is the name of the scratch, network and builder container of the build of release word.
func buildName(word string) string {
	return "baori-build-" + strings.TrimPrefix(release(word).Digest, "sha256:")[:16]
}

// digestOf is a sha256 digest of a short word, for sources and releases.
func digestOf(word string) string {
	sum := sha256.Sum256([]byte(word))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// fixture is a builder over a stand-in engine with the sources named, plenty of free disk and default
// configuration with two BAORI_* names.
func fixture(t *testing.T, docker *standin, words ...string) *Builder {
	t.Helper()
	held := map[string][]byte{}
	for _, word := range words {
		held[digestOf(word)] = []byte("archive of " + word)
	}
	cfg := Defaults()
	cfg.EnvNames = []string{"BAORI_CONNECTOR_KEY", "BAORI_EGRET_TOKEN"}
	cfg.StateDir = t.TempDir()
	b := New(Options{Config: cfg, Docker: docker.client(), Sources: sources{held: held}})
	b.free = func(string) (uint64, error) { return 100 << 30, nil }
	b.lookup = func(context.Context, string) ([]string, error) { return registryAddresses(), nil }
	return b
}

// registryAddresses is what the stand-in resolver gives for the registry: one IPv4 and one IPv6 address.
func registryAddresses() []string {
	return []string{"104.16.1.34", "2606:4700::6810:122"}
}

// release is a signed release with a digest of word.
func release(word string) chain.Signed {
	return chain.Signed{Digest: digestOf("release " + word)}
}
