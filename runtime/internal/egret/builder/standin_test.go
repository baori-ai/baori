package builder

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/builder/egressproxy"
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
	// caPEM is the build CA every -proxy box publishes in its log as it starts; nil publishes none.
	caPEM []byte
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
	ca, _ := egressproxy.NewCA("registry.npmjs.org", time.Now())
	return &standin{
		caPEM:    ca.PEM(),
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

// start runs a box: a probe prints the kernel it landed on, and a proxy publishes the build CA first.
func (s *standin) start(one *box) {
	s.mu.Lock()
	defer s.mu.Unlock()
	one.started, one.does = true, s.behave(one.name, one.env)
	if strings.HasSuffix(one.name, "-probe") {
		one.does = outcome{logs: s.landed + "\n"}
	}
	if strings.HasSuffix(one.name, "-proxy") && s.caPEM != nil {
		one.does.logs = string(egressproxy.CALine(s.caPEM)) + one.does.logs
	}
	s.starts = append(s.starts, one.name)
}

func (s *standin) act(w http.ResponseWriter, r *http.Request, one *box, action string, data []byte) {
	switch action {
	case "POST start":
		s.start(one)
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
	s.put[name] = append(s.put[name], tarNames(data)...)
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
