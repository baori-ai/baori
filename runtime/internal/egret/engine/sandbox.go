package engine

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// The log limits: the engine keeps at most logFiles files of logSize of a sandbox's output on the host, and the
// client reads at most maxLogs of it, which is all the engine keeps.
const (
	logSize  = "4m"
	logFiles = "2"
	maxLogs  = 8 << 20
)

// Sandbox is one container the builder runs: its image, the VM-class runtime, the user, the command and the only
// environment values it gets, the CPU (in billionths of a CPU), memory and process quotas, the network, the host
// names it resolves without a DNS server (name:address, written to its /etc/hosts), the one named volume and where
// it is mounted, and its labels. Every sandbox has a read-only root, a small /tmp, every capability
// dropped and no new privileges; nothing else of the host is mounted, and its logs are capped on the host.
type Sandbox struct {
	Name     string
	Image    string
	Runtime  string
	User     string
	Cmd      []string
	Env      []string
	NanoCPUs int64
	Memory   int64
	Pids     int64
	Network  string
	Hosts    []string
	Volume   string
	Target   string
	Labels   map[string]string
}

type sandboxBody struct {
	Image      string            `json:"Image"`
	User       string            `json:"User"`
	Cmd        []string          `json:"Cmd"`
	Env        []string          `json:"Env"`
	Labels     map[string]string `json:"Labels"`
	HostConfig sandboxHost       `json:"HostConfig"`
}

type sandboxHost struct {
	Runtime        string            `json:"Runtime,omitempty"`
	NanoCPUs       int64             `json:"NanoCpus,omitempty"`
	Memory         int64             `json:"Memory,omitempty"`
	MemorySwap     int64             `json:"MemorySwap,omitempty"`
	PidsLimit      int64             `json:"PidsLimit,omitempty"`
	ReadonlyRootfs bool              `json:"ReadonlyRootfs"`
	CapDrop        []string          `json:"CapDrop"`
	SecurityOpt    []string          `json:"SecurityOpt"`
	NetworkMode    string            `json:"NetworkMode"`
	ExtraHosts     []string          `json:"ExtraHosts,omitempty"`
	Tmpfs          map[string]string `json:"Tmpfs"`
	Mounts         []mount           `json:"Mounts"`
	LogConfig      logConfig         `json:"LogConfig"`
}

// logConfig is the sandbox's log driver: the engine's local driver with a size cap, so a build that prints without
// end fills at most 8 MiB of the host's disk.
type logConfig struct {
	Type   string            `json:"Type"`
	Config map[string]string `json:"Config"`
}

type mount struct {
	Type   string `json:"Type"`
	Source string `json:"Source"`
	Target string `json:"Target"`
}

// Create creates the sandbox container, not started, and gives its id. Swap is set equal to memory so the memory
// quota cannot be stretched with swap.
func (c *Client) Create(ctx context.Context, box Sandbox) (string, error) {
	mounts := []mount{}
	if box.Volume != "" {
		mounts = append(mounts, mount{Type: "volume", Source: box.Volume, Target: box.Target})
	}
	body := sandboxBody{
		Image: box.Image, User: box.User, Cmd: box.Cmd, Env: box.Env, Labels: box.Labels,
		HostConfig: sandboxHost{
			Runtime: box.Runtime, NanoCPUs: box.NanoCPUs, Memory: box.Memory, MemorySwap: box.Memory,
			PidsLimit: box.Pids, ReadonlyRootfs: true, CapDrop: []string{"ALL"},
			SecurityOpt: []string{"no-new-privileges"}, NetworkMode: box.Network, ExtraHosts: box.Hosts,
			Tmpfs: map[string]string{"/tmp": "rw,noexec,nosuid,size=64m"}, Mounts: mounts,
			LogConfig: logConfig{Type: "local", Config: map[string]string{"max-size": logSize, "max-file": logFiles}},
		},
	}
	var made struct {
		ID string `json:"Id"`
	}
	path := "/containers/create?name=" + url.QueryEscape(box.Name)
	if err := c.exchange(ctx, http.MethodPost, path, body, &made); err != nil {
		return "", err
	}
	return made.ID, nil
}

// Start starts a created container.
func (c *Client) Start(ctx context.Context, id string) error {
	return c.exchange(ctx, http.MethodPost, "/containers/"+url.PathEscape(id)+"/start", nil, nil)
}

// Wait waits until the container stops and gives its exit code. It ends early with ctx.
func (c *Client) Wait(ctx context.Context, id string) (int64, error) {
	var waited struct {
		StatusCode int64 `json:"StatusCode"`
	}
	path := "/containers/" + url.PathEscape(id) + "/wait?condition=not-running"
	if err := c.exchange(ctx, http.MethodPost, path, nil, &waited); err != nil {
		return 0, err
	}
	return waited.StatusCode, nil
}

// Kill kills the container. A container that is gone or already stopped is not an error.
func (c *Client) Kill(ctx context.Context, id string) error {
	err := gone(c.exchange(ctx, http.MethodPost, "/containers/"+url.PathEscape(id)+"/kill", nil, nil))
	var said *APIError
	if errors.As(err, &said) && said.Status == http.StatusConflict {
		return nil
	}
	return err
}

// Remove removes the container, running or not. A container that is gone is not an error.
func (c *Client) Remove(ctx context.Context, id string) error {
	return gone(c.exchange(ctx, http.MethodDelete, "/containers/"+url.PathEscape(id)+"?force=true", nil, nil))
}

// State is what the engine says about a container: whether it is running, whether the kernel killed it for memory,
// its exit code and the runtime it runs under.
type State struct {
	Running   bool
	OOMKilled bool
	ExitCode  int64
	Runtime   string
}

// Inspect reads a container's state and runtime.
func (c *Client) Inspect(ctx context.Context, id string) (State, error) {
	var read struct {
		State struct {
			Running   bool  `json:"Running"`
			OOMKilled bool  `json:"OOMKilled"`
			ExitCode  int64 `json:"ExitCode"`
		} `json:"State"`
		HostConfig struct {
			Runtime string `json:"Runtime"`
		} `json:"HostConfig"`
	}
	if err := c.exchange(ctx, http.MethodGet, "/containers/"+url.PathEscape(id)+"/json", nil, &read); err != nil {
		return State{}, err
	}
	return State{
		Running: read.State.Running, OOMKilled: read.State.OOMKilled, ExitCode: read.State.ExitCode,
		Runtime: read.HostConfig.Runtime,
	}, nil
}

// Logs reads up to 8 MiB, all the engine keeps, of a container's standard output and error, in the order written,
// with the engine's stream headers taken off.
func (c *Client) Logs(ctx context.Context, id string) ([]byte, error) {
	answer, err := c.send(ctx, request{
		method: http.MethodGet, path: "/containers/" + url.PathEscape(id) + "/logs?stdout=1&stderr=1",
	})
	if err != nil {
		return nil, err
	}
	defer func() { _ = answer.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(answer.Body, maxLogs))
	if err != nil {
		return nil, fmt.Errorf("engine: reading the logs of %s: %w", id, err)
	}
	return Demux(raw), nil
}

// Demux takes the 8-byte stream headers off the engine's log stream and gives the payloads joined. A stream that does
// not start with a header (a container with a terminal) is given back as it is.
func Demux(raw []byte) []byte {
	var out bytes.Buffer
	rest := raw
	for len(rest) >= 8 {
		if rest[0] > 2 || rest[1] != 0 || rest[2] != 0 || rest[3] != 0 {
			return raw
		}
		size := int(binary.BigEndian.Uint32(rest[4:8]))
		end := min(8+size, len(rest))
		out.Write(rest[8:end])
		rest = rest[end:]
	}
	return out.Bytes()
}
