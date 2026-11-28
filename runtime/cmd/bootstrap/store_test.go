package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// declaredImage is the image with a compiled store choice in its files, as a build that declared a Data API store
// in config/store.ts leaves it.
func declaredImage(t *testing.T) image {
	t.Helper()
	dir := t.TempDir()
	img := imageFiles()
	img.storeConfig = filepath.Join(dir, "store.json")
	img.connections = filepath.Join(dir, "connections.json")
	img.data = filepath.Join(dir, "data")
	if err := os.WriteFile(img.storeConfig, []byte(`{"store":1,"connection":"runs"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return img
}

// flagValue is the value given after a flag, empty when the flag is absent.
func flagValue(args []string, flag string) string {
	at := slices.Index(args, flag)
	if at < 0 || at+1 >= len(args) {
		return ""
	}
	return args[at+1]
}

// argsCase is one row of the AC-7 table: an image, its settings, and the store, store choice and wakes both serve
// and guard wake must carry.
type argsCase struct {
	name                      string
	img                       image
	env                       map[string]string
	store, storeConfig, wakes string
}

// @obligation AC-7 SD-02
// Covers AC-7
func TestAC7GuardAndWakeArgsCarryTheDeclaredStore(t *testing.T) {
	declared := declaredImage(t)
	bare := imageFiles()
	bare.storeConfig = filepath.Join(t.TempDir(), "store.json")
	group := map[string]string{keyWakesGroup: "baori-production"}
	local := filepath.Join(declared.data, "baori.db")
	for _, c := range []argsCase{
		{"declared store with the wakes group", declared, group, local, declared.storeConfig, wakesEventBridge},
		{"declared store with no wakes group", declared, nil, local, declared.storeConfig, ""},
		{"no declared store with the wakes group", bare, group, storeMemory, "", ""},
		{"no declared store and no wakes group", bare, nil, storeMemory, "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			serve := guardArgs(env(c.env), c.img, loopbackGuard)
			checkStoreFlags(t, c, serve)
			checkStoreFlags(t, c, wakeArgs(serve, []byte("{}"), time.Minute))
		})
	}
}

// checkStoreFlags checks one command's store, store choice, connections and wakes flags against the row.
func checkStoreFlags(t *testing.T, c argsCase, args []string) {
	t.Helper()
	got := []string{flagValue(args, "--store"), flagValue(args, "--store-config"), flagValue(args, "--wakes")}
	if want := []string{c.store, c.storeConfig, c.wakes}; !slices.Equal(got, want) {
		t.Fatalf("%s carries store, store-config and wakes %q, want %q: %v", args[0], got, want, args)
	}
	if c.storeConfig != "" && flagValue(args, "--connections") != c.img.connections {
		t.Fatalf("%s does not name the image's connections: %v", args[0], args)
	}
	if c.wakes == wakesEventBridge && c.store == storeMemory {
		t.Fatalf("%s arms EventBridge wakes on the memory store: %v", args[0], args)
	}
}

// @obligation AC-7 SD-02
// Covers AC-7
func TestAC7NoArgumentCarriesTheConnectionItself(t *testing.T) {
	img := declaredImage(t)
	address := "postgres://" + "runs.internal/baori"
	serve := guardArgs(env(map[string]string{keyWakesGroup: "g", "DB_URL": address}), img, loopbackGuard)
	for _, arg := range serve {
		if strings.Contains(arg, address) || strings.Contains(arg, "secret") {
			t.Fatalf("serve's arguments carry a connection value: %v", serve)
		}
	}
}

func TestALambdaImageWithNoDeclaredStoreLogsTheFix(t *testing.T) {
	bare := imageFiles()
	bare.storeConfig = filepath.Join(t.TempDir(), "store.json")
	var log strings.Builder
	warnNoStore(&log, bare, false)
	if log.Len() != 0 {
		t.Fatalf("the server mode logged %q", log.String())
	}
	warnNoStore(&log, bare, true)
	if !strings.Contains(log.String(), "declare the Data API store in config/store.ts") {
		t.Fatalf("the Lambda image logged %q", log.String())
	}
	log.Reset()
	warnNoStore(&log, declaredImage(t), true)
	if log.Len() != 0 {
		t.Fatalf("a Lambda image with a declared store logged %q", log.String())
	}
}

// @obligation AC-63
func TestAC63ACloudImageWithNoDeclaredStoreStillGivesTheGuardTheDurableStoresFlags(t *testing.T) {
	bare := imageFiles()
	bare.storeConfig = filepath.Join(t.TempDir(), "store.json")
	for _, target := range []string{"azure", "gcp", "digitalocean"} {
		serve := guardArgs(env(map[string]string{keyTarget: target}), bare, serverGuard)
		if flagValue(serve, "--store") != filepath.Join(bare.data, "baori.db") ||
			flagValue(serve, "--store-config") != bare.storeConfig {
			t.Errorf("on %s serve got %v", target, serve)
		}
	}
	aws := guardArgs(env(map[string]string{keyTarget: "aws"}), bare, serverGuard)
	if flagValue(aws, "--store") != storeMemory {
		t.Errorf("an image elsewhere with no declared store got %v", aws)
	}
}
