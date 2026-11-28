// Package builder is the server builder (I18): it builds a signed release's source archive into the B26 agent image
// in one separate sandboxed builder container per build, never inside the connector, and re-runs the made-up case
// copies and the attack fixtures from the build with no network. The sandbox runs under a VM-class runtime (gVisor
// runsc by default, Kata accepted) as user 2000 with a read-only root, quotas, no secrets, no connection keys and a
// canary for every BAORI_* name, and reaches only the package registry through a TLS-terminating proxy that lets
// through package fetches alone, under a CA made in memory for that build and trusted only inside it. A missing
// sandbox runtime refuses every build with builder-sandbox-missing (fail closed); a failed build removes its scratch
// and image and never touches the running release.
package builder

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The runtimes the builder accepts as a sandbox: gVisor and Kata Containers.
const (
	RuntimeGVisor = "runsc"
	RuntimeKata   = "kata-runtime"
)

// The sizes the configuration reads.
const (
	mib = int64(1) << 20
	gib = int64(1) << 30
)

// Config is the builder's configuration with its owner-delegated defaults.
type Config struct {
	Runtime      string
	Timeout      time.Duration
	NanoCPUs     int64
	Memory       int64
	Pids         int64
	Slots        int
	Queue        int
	Scratch      int64
	MinFree      int64
	Registry     string
	Image        string
	ProxyImage   string
	StateDir     string
	RuntimeImage string
	Port         int
	EnvNames     []string
}

// Defaults is the configuration with nothing set: runsc, 15 minutes, 1 CPU, 768 MiB, 512 processes, 2 builds at
// once, 8 waiting, a 4 GiB scratch, 4 GiB free on the state volume, registry.npmjs.org:443, and the B26 runtime image
// and port.
func Defaults() Config {
	return Config{
		Runtime: RuntimeGVisor, Timeout: 15 * time.Minute, NanoCPUs: 1_000_000_000, Memory: 768 * mib, Pids: 512,
		Slots: 2, Queue: 8, Scratch: 4 * gib, MinFree: 4 * gib, Registry: "registry.npmjs.org:443",
		Image: "baori-builder:latest", ProxyImage: "baori-connector:latest", StateDir: "/var/lib/connector",
		RuntimeImage: "baori-runtime:latest", Port: 4317,
	}
}

// setting reads one BAORI_* value into the configuration.
type setting struct {
	name string
	read func(cfg *Config, value string) error
}

func settings() []setting {
	return []setting{
		{"BAORI_BUILDER_RUNTIME", readRuntime},
		{"BAORI_BUILDER_TIMEOUT", func(c *Config, v string) error { return readDuration(&c.Timeout, v) }},
		{"BAORI_BUILDER_CPUS", readCPUs},
		{"BAORI_BUILDER_MEMORY", func(c *Config, v string) error { return readSize(&c.Memory, v) }},
		{"BAORI_BUILDER_PIDS", func(c *Config, v string) error { return readCount(&c.Pids, v) }},
		{"BAORI_BUILDER_SLOTS", func(c *Config, v string) error { return readInt(&c.Slots, v, 1) }},
		{"BAORI_BUILDER_QUEUE", func(c *Config, v string) error { return readInt(&c.Queue, v, 0) }},
		{"BAORI_BUILDER_SCRATCH", func(c *Config, v string) error { return readSize(&c.Scratch, v) }},
		{"BAORI_BUILDER_MIN_FREE", func(c *Config, v string) error { return readSize(&c.MinFree, v) }},
		{"BAORI_BUILDER_REGISTRY", readRegistry},
		{"BAORI_BUILDER_IMAGE", func(c *Config, v string) error { c.Image = v; return nil }},
		{"BAORI_BUILDER_PROXY_IMAGE", func(c *Config, v string) error { c.ProxyImage = v; return nil }},
		{"BAORI_CONNECTOR_DIR", func(c *Config, v string) error { c.StateDir = v; return nil }},
	}
}

// FromEnv reads the configuration from the connector's environment, as os.Environ gives it. Every BAORI_* name in it
// becomes a canary name; no value ever reaches the sandbox. A value that does not read is an error naming the key and
// the fix.
func FromEnv(environ []string) (Config, error) {
	cfg := Defaults()
	values := map[string]string{}
	for _, pair := range environ {
		name, value, _ := strings.Cut(pair, "=")
		if strings.HasPrefix(name, "BAORI_") {
			values[name] = value
			cfg.EnvNames = append(cfg.EnvNames, name)
		}
	}
	slices.Sort(cfg.EnvNames)
	for _, one := range settings() {
		value, ok := values[one.name]
		if !ok || value == "" {
			continue
		}
		if err := one.read(&cfg, value); err != nil {
			return Config{}, fmt.Errorf("%s=%q does not read: %w", one.name, value, err)
		}
	}
	return cfg, nil
}

func readRuntime(cfg *Config, value string) error {
	if value != RuntimeGVisor && value != RuntimeKata {
		return fmt.Errorf("set it to %s (gVisor) or %s (Kata Containers); a build never runs on runc", RuntimeGVisor,
			RuntimeKata)
	}
	cfg.Runtime = value
	return nil
}

func readRegistry(cfg *Config, value string) error {
	host, port, ok := strings.Cut(value, ":")
	if !ok || host == "" || strings.ContainsAny(host, "/@ ") {
		return fmt.Errorf("set it to the registry's host and port, like registry.npmjs.org:443")
	}
	if number, err := strconv.Atoi(port); err != nil || number < 1 || number > 65535 {
		return fmt.Errorf("set the port after the colon to a number from 1 to 65535")
	}
	cfg.Registry = strings.ToLower(value)
	return nil
}

func readDuration(field *time.Duration, value string) error {
	read, err := time.ParseDuration(value)
	if err != nil || read <= 0 {
		return fmt.Errorf("set it to a positive duration, like 15m")
	}
	*field = read
	return nil
}

func readCPUs(cfg *Config, value string) error {
	read, err := strconv.ParseFloat(value, 64)
	if err != nil || read <= 0 || read > 64 {
		return fmt.Errorf("set it to a number of CPUs above 0, like 1 or 0.5")
	}
	cfg.NanoCPUs = int64(read * 1e9)
	return nil
}

func readCount(field *int64, value string) error {
	read, err := strconv.ParseInt(value, 10, 64)
	if err != nil || read < 1 {
		return fmt.Errorf("set it to a whole number above 0")
	}
	*field = read
	return nil
}

func readInt(field *int, value string, least int) error {
	read, err := strconv.Atoi(value)
	if err != nil || read < least {
		return fmt.Errorf("set it to a whole number of at least %d", least)
	}
	*field = read
	return nil
}

// readSize reads a size in bytes, or with a MiB or GiB suffix.
func readSize(field *int64, value string) error {
	unit := int64(1)
	number := value
	for suffix, size := range map[string]int64{"MiB": mib, "GiB": gib} {
		if trimmed, ok := strings.CutSuffix(value, suffix); ok {
			number, unit = trimmed, size
		}
	}
	read, err := strconv.ParseInt(number, 10, 64)
	if err != nil || read < 1 || read > (1<<50)/unit {
		return fmt.Errorf("set it to a size like 768MiB or 4GiB")
	}
	*field = read * unit
	return nil
}
