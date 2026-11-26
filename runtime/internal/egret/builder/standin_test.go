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
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/engine"
)

// The names the tests use more than twice.
const (
	toolsFile   = ".baori/tools.json"
	networks    = "networks"
	create      = "create"
	createCall  = "POST /containers/create"
	npmRegistry = "registry.npmjs.org:443"
	runtimeRunc = "runc"
)

// outcome is what a stand-in container does once started: its exit code, whether the kernel killed it for memory,
// its logs, the files of its .baori folder, and whether it hangs until killed or until hold is closed.
type outcome struct {
	exit   int64
	oom    bool
	logs   string
	output map[string]string
	hang   bool
	hold   chan struct{}
}

// box is one stand-in container: its create body, environment and what it does.
type box struct {
	name    string
	body    map[string]any
	env     []string
	does    outcome
	started bool
	killed  chan struct{}
}

// standin is a Docker Engine API stand-in in the same process, so builds run on synctest's clock. It keeps
// containers, volumes, networks and images, records every call, and asks behave what each started container does.
type standin struct {
	mu       sync.Mutex
	runtimes []string
	calls    []string
	boxes    map[string]*box
	volumes  map[string]int64
	networks map[string]bool
	images   map[string][]byte
	put      map[string][]string
	behave   func(name string, env []string) outcome
	starts   []string
	made     map[string]*box
	inside   map[string]bool
	fails    string
	layout   map[string]string
	// joined is the network each container was connected to, under the address the stand-in gave it there.
	joined map[string]string
	// unaddressed, when set, gives no container an address on any network.
	unaddressed bool
	// rawArchive, when set, is what every archive read answers.
	rawArchive []byte
	// tags names images: each tag and the image it names.
	tags map[string]string
	// forced is set when any image removal asks for force.
	forced bool
	// kernel is the kernel the engine runs on, and landed the one a probe container prints.
	kernel string
	landed string
	// inUse holds the images a container runs, which the engine will not delete.
	inUse map[string]bool
	// dfFails, when set, makes every disk usage report fail.
	dfFails bool
	// stall, when set, makes every call with this prefix wait until its caller gives up.
	stall string
}

func newStandin(runtimes ...string) *standin {
	return &standin{
		runtimes: runtimes, boxes: map[string]*box{}, volumes: map[string]int64{}, networks: map[string]bool{},
		images: map[string][]byte{}, put: map[string][]string{}, made: map[string]*box{}, inside: map[string]bool{},
		joined: map[string]string{}, behave: func(string, []string) outcome { return okOutcome() },
		tags: map[string]string{}, kernel: "6.8.0-host", landed: "4.4.0", inUse: map[string]bool{},
	}
}

// okOutcome is a build that writes a valid .baori folder and exits 0.
func okOutcome() outcome {
	return outcome{output: map[string]string{
		".baori/plans/refund.json": `{"plan":1}`, ".baori/entries.json": `{}`, toolsFile: `{}`,
		".baori/cases/real.yaml": "never copied",
	}}
}

func (s *standin) RoundTrip(r *http.Request) (*http.Response, error) {
	recorder := httptest.NewRecorder()
	s.serve(recorder, r)
	return recorder.Result(), nil
}

func (s *standin) client() *engine.Client {
	return engine.Over(s)
}

func (s *standin) record(r *http.Request) (string, []byte) {
	data, _ := io.ReadAll(r.Body)
	call := r.Method + " " + strings.TrimPrefix(r.URL.Path, "/v1.43")
	s.mu.Lock()
	s.calls = append(s.calls, call)
	s.mu.Unlock()
	return call, data
}

func (s *standin) serve(w http.ResponseWriter, r *http.Request) {
	call, data := s.record(r)
	if s.refused(r, call) {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	parts := strings.Split(strings.TrimPrefix(call, r.Method+" /"), "/")
	switch parts[0] {
	case "info":
		s.info(w)
	case "containers":
		s.container(w, r, parts, data)
	case networks, "volumes":
		s.resource(w, r, parts, data)
		s.connect(call, parts, data)
	case "system":
		s.usage(w)
	case "build":
		s.build(w, r, data)
	case "images":
		s.image(w, r, parts)
	default:
		w.WriteHeader(http.StatusNotImplemented)
	}
}

func (s *standin) info(w http.ResponseWriter) {
	runtimes := map[string]any{runtimeRunc: map[string]any{"path": runtimeRunc}}
	for _, name := range s.runtimes {
		runtimes[name] = map[string]any{"path": "/usr/local/bin/" + name}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"Runtimes": runtimes, "ServerVersion": "27.0", "KernelVersion": s.kernel,
	})
}

func (s *standin) container(w http.ResponseWriter, r *http.Request, parts []string, data []byte) {
	if parts[1] == create {
		s.create(w, r.URL.Query().Get("name"), data)
		return
	}
	s.mu.Lock()
	one := s.boxes[parts[1]]
	s.mu.Unlock()
	if one == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	action := r.Method
	if len(parts) > 2 {
		action += " " + parts[2]
	}
	s.act(w, r, one, action, data)
}

func (s *standin) create(w http.ResponseWriter, name string, data []byte) {
	var body map[string]any
	_ = json.Unmarshal(data, &body)
	env := []string{}
	if listed, ok := body["Env"].([]any); ok {
		for _, one := range listed {
			env = append(env, fmt.Sprint(one))
		}
	}
	s.mu.Lock()
	s.boxes[name] = &box{name: name, body: body, env: env, killed: make(chan struct{})}
	s.made[name] = s.boxes[name]
	s.mu.Unlock()
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]string{"Id": name})
}

func (s *standin) act(w http.ResponseWriter, r *http.Request, one *box, action string, data []byte) {
	switch action {
	case "POST start":
		s.mu.Lock()
		one.started, one.does = true, s.behave(one.name, one.env)
		if strings.HasSuffix(one.name, "-probe") {
			one.does = outcome{logs: s.landed + "\n"}
		}
		s.starts = append(s.starts, one.name)
		s.mu.Unlock()
	case "POST wait":
		s.wait(w, r, one)
		return
	case "POST kill":
		s.kill(one)
	case "DELETE":
		s.mu.Lock()
		delete(s.boxes, one.name)
		s.mu.Unlock()
	case "GET json":
		s.inspect(w, one)
		return
	case "GET logs":
		_, _ = w.Write(framed(one.does.logs))
		return
	case "PUT archive":
		s.keepPut(one.name, data)
	case "GET archive":
		s.archive(w, r, one)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// inspect answers a container's state, runtime and its address on the network it was connected to.
func (s *standin) inspect(w http.ResponseWriter, one *box) {
	s.mu.Lock()
	network := s.joined[one.name]
	if s.unaddressed {
		network = "elsewhere"
	}
	s.mu.Unlock()
	_, _ = fmt.Fprintf(w, `{"State":{"OOMKilled":%t,"ExitCode":%d},"HostConfig":{"Runtime":"runsc"},`+
		`"NetworkSettings":{"Networks":{%q:{"IPAddress":"172.30.0.2"}}}}`, one.does.oom, one.does.exit, network)
}

func (s *standin) kill(one *box) {
	s.mu.Lock()
	defer s.mu.Unlock()
	select {
	case <-one.killed:
	default:
		close(one.killed)
	}
}

func (s *standin) keepPut(name string, data []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.put[name] = tarNames(data)
}

func (s *standin) archive(w http.ResponseWriter, r *http.Request, one *box) {
	switch {
	case s.rawArchive != nil:
		_, _ = w.Write(s.rawArchive)
	case r.URL.Query().Get("path") == "/var/task":
		_, _ = w.Write(tarOf(s.layout))
	default:
		_, _ = w.Write(tarOf(one.does.output))
	}
}

func (s *standin) wait(w http.ResponseWriter, r *http.Request, one *box) {
	hold := one.does.hold
	if one.does.hang && hold == nil {
		hold = make(chan struct{})
	}
	if hold != nil {
		select {
		case <-hold:
		case <-one.killed:
			_, _ = io.WriteString(w, `{"StatusCode":137}`)
			return
		case <-r.Context().Done():
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
	}
	_, _ = fmt.Fprintf(w, `{"StatusCode":%d}`, one.does.exit)
}

func (s *standin) resource(w http.ResponseWriter, r *http.Request, parts []string, data []byte) {
	var body map[string]any
	_ = json.Unmarshal(data, &body)
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case r.Method == http.MethodPost && parts[0] == networks && parts[1] == create:
		s.networks[fmt.Sprint(body["Name"])] = body["Internal"] == true
		s.inside[fmt.Sprint(body["Name"])] = body["Internal"] == true
	case r.Method == http.MethodPost && parts[0] == "volumes":
		s.volumes[fmt.Sprint(body["Name"])] = 0
	case r.Method == http.MethodDelete && parts[0] == networks:
		delete(s.networks, parts[1])
	case r.Method == http.MethodDelete:
		delete(s.volumes, parts[1])
	}
	w.WriteHeader(http.StatusOK)
}

// connect records the network a container was connected to, so inspect gives it an address there.
func (s *standin) connect(call string, parts []string, data []byte) {
	if !strings.HasSuffix(call, "/connect") {
		return
	}
	var body struct {
		Container string `json:"Container"`
	}
	_ = json.Unmarshal(data, &body)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.joined[body.Container] = parts[1]
}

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
	return b
}

// release is a signed release with a digest of word.
func release(word string) chain.Signed {
	return chain.Signed{Digest: digestOf("release " + word)}
}
