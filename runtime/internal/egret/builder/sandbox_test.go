package builder

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

// The create body fields the tests read.
const (
	fieldNetwork = "NetworkMode"
	fieldRuntime = "Runtime"
)

// fieldsAre fails the test unless every field of want has its value in got.
func fieldsAre(t *testing.T, got, want map[string]any) {
	t.Helper()
	for key, value := range want {
		if got[key] != value {
			t.Fatalf("%s = %v, want %v", key, got[key], value)
		}
	}
}

// onlyCanariesAndProxy fails the test if the sandbox environment holds anything but a canary for a BAORI_* name,
// the proxy, the registry and the scratch paths.
func onlyCanariesAndProxy(t *testing.T, env []string) {
	t.Helper()
	for _, pair := range env {
		key, value, _ := strings.Cut(pair, "=")
		canary := strings.HasPrefix(key, "BAORI_") && strings.HasPrefix(value, "baori-canary-")
		allowed := strings.HasPrefix(value, "http://proxy:3128") || strings.HasPrefix(value, "/build/") ||
			value == "https://registry.npmjs.org/" || key == "BUILDER_MIN_FREE" ||
			pair == "npm_config_update_notifier=false"
		if !canary && !allowed {
			t.Fatalf("the sandbox environment holds %s", key)
		}
	}
}

// @obligation AC-56
// TestDefaultQuotas proves with default configuration the builder container is created with the runsc runtime, 1
// CPU, 768 MiB memory with no extra swap, 512 processes, user 2000, a read-only root, the scratch volume as its one
// mount, the build's internal network, and an environment holding only the proxy, the scratch paths and a canary
// for every BAORI_* name.
func TestDefaultQuotas(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	if _, err := fixture(t, docker, "a").Build(t.Context(), release("a"), digestOf("a")); err != nil {
		t.Fatalf("build: %v", err)
	}
	name := buildName("a")
	created := docker.creates(name)
	host, _ := created["HostConfig"].(map[string]any)
	fieldsAre(t, host, map[string]any{
		fieldRuntime: RuntimeGVisor, "NanoCpus": float64(1e9), "Memory": float64(768 << 20),
		"MemorySwap": float64(768 << 20), "PidsLimit": float64(512), "ReadonlyRootfs": true, fieldNetwork: name,
	})
	mounts, _ := host["Mounts"].([]any)
	if created["User"] != "2000:2000" || len(mounts) != 1 {
		t.Fatalf("user %v, mounts %v", created["User"], mounts)
	}
	only, _ := mounts[0].(map[string]any)
	fieldsAre(t, only, map[string]any{"Source": name, "Type": "volume", "Target": "/build"})
	onlyCanariesAndProxy(t, docker.boxEnv(name))
	if !docker.networkInternal(name) {
		t.Fatal("the build network is not internal")
	}
	logs, _ := host["LogConfig"].(map[string]any)
	if logs["Type"] != "local" {
		t.Fatalf("the builder's logs are not capped: %v", logs)
	}
}

// TestConfigReadsEveryBuilderKey proves every BAORI_BUILDER_* key is read with its unit, and every BAORI_* name
// becomes a canary name.
func TestConfigReadsEveryBuilderKey(t *testing.T) {
	cfg, err := FromEnv([]string{
		"BAORI_BUILDER_RUNTIME=kata-runtime", "BAORI_BUILDER_TIMEOUT=20m", "BAORI_BUILDER_CPUS=0.5",
		"BAORI_BUILDER_MEMORY=1GiB", "BAORI_BUILDER_PIDS=256", "BAORI_BUILDER_SLOTS=3", "BAORI_BUILDER_QUEUE=0",
		"BAORI_BUILDER_SCRATCH=2048MiB", "BAORI_BUILDER_MIN_FREE=1073741824", "BAORI_BUILDER_REGISTRY=NPM.example:8443",
		"BAORI_BUILDER_IMAGE=b:1", "BAORI_BUILDER_PROXY_IMAGE=c:1", "BAORI_CONNECTOR_DIR=/state", "PATH=/bin",
		"BAORI_EMPTY=",
	})
	want := Defaults()
	want.Runtime, want.Timeout, want.NanoCPUs, want.Memory, want.Pids = RuntimeKata, 20*time.Minute, 5e8, 1<<30, 256
	want.Slots, want.Queue, want.Scratch, want.MinFree = 3, 0, 2<<30, 1<<30
	want.Registry, want.Image, want.ProxyImage, want.StateDir = "npm.example:8443", "b:1", "c:1", "/state"
	want.EnvNames = cfg.EnvNames
	if err != nil || !reflect.DeepEqual(cfg, want) {
		t.Fatalf("got %+v %v", cfg, err)
	}
	if len(cfg.EnvNames) != 14 || cfg.EnvNames[0] != "BAORI_BUILDER_CPUS" {
		t.Fatalf("canary names %v", cfg.EnvNames)
	}
}

// TestConfigDefaultsAreTheOwnerNumbers proves an empty environment gives runsc, 15 minutes, 1 CPU, 768 MiB, 512
// processes, 2 slots, 8 waiting, a 4 GiB scratch and 4 GiB free.
func TestConfigDefaultsAreTheOwnerNumbers(t *testing.T) {
	cfg, err := FromEnv(nil)
	want := Config{
		Runtime: "runsc", Timeout: 15 * time.Minute, NanoCPUs: 1e9, Memory: 768 << 20, Pids: 512, Slots: 2, Queue: 8,
		Scratch: 4 << 30, MinFree: 4 << 30, Registry: npmRegistry, Image: "baori-builder:latest",
		ProxyImage: "baori-connector:latest", StateDir: "/var/lib/connector", RuntimeImage: "baori-runtime:latest",
		Port: 4317,
	}
	if err != nil || !reflect.DeepEqual(cfg, want) {
		t.Fatalf("got %+v %v", cfg, err)
	}
}

// TestConfigRefusesWhatDoesNotRead proves runc and every unreadable value are refused with the key and the fix.
func TestConfigRefusesWhatDoesNotRead(t *testing.T) {
	for _, pair := range []string{
		"BAORI_BUILDER_RUNTIME=runc", "BAORI_BUILDER_TIMEOUT=-1m", "BAORI_BUILDER_CPUS=zero",
		"BAORI_BUILDER_MEMORY=lots", "BAORI_BUILDER_PIDS=0", "BAORI_BUILDER_SLOTS=0", "BAORI_BUILDER_QUEUE=-1",
		"BAORI_BUILDER_REGISTRY=registry.npmjs.org", "BAORI_BUILDER_REGISTRY=a:99999", "BAORI_BUILDER_REGISTRY=:443",
	} {
		_, err := FromEnv([]string{pair})
		key, _, _ := strings.Cut(pair, "=")
		if err == nil || !strings.Contains(err.Error(), key) || !strings.Contains(err.Error(), "set ") {
			t.Fatalf("%s gave %v", pair, err)
		}
	}
}
