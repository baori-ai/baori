package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// testConsole is a valid console address.
const testConsole = "https://console.example.com"

// settingsEnv is the settings a boot reads, with the port file in a folder the test owns.
func settingsEnv(t *testing.T, values map[string]string) (func(string) string, string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "worker.port")
	all := map[string]string{keyPortFile: file}
	for key, value := range values {
		all[key] = value
	}
	return env(all), file
}

// @obligation AC-4
func TestAC4AValidConsoleAddressReachesServeAndWakeAndUnsetAddsNothing(t *testing.T) {
	img := imageFiles()
	serve := guardArgs(env(map[string]string{keyConsole: testConsole}), img, loopbackGuard)
	if flagValue(serve, "--console") != testConsole {
		t.Fatalf("serve args %v lack the console", serve)
	}
	if wake := wakeArgs(serve, []byte("{}"), 0); flagValue(wake, "--console") != testConsole {
		t.Fatalf("wake args %v lack the console", wake)
	}
	if slices.Contains(guardArgs(env(nil), img, loopbackGuard), "--console") {
		t.Fatal("an unset console added a flag")
	}
}

// @obligation AC-4
func TestAC4ABadConsoleAddressStopsBootNamingTheSetting(t *testing.T) {
	t.Setenv(helperKey, "exit")
	for _, bad := range []string{"console.example.com", "ftp://console.example.com", "http://", "javascript:alert(1)"} {
		img, addr := standIns(t)
		get, _ := settingsEnv(t, map[string]string{keyConsole: bad, keyGuardAddr: addr})
		log := &lockedLog{}
		if code := run(t.Context(), get, img, log); code != exitRefused ||
			!strings.Contains(log.String(), keyConsole) || strings.Contains(log.String(), "mode=") {
			t.Fatalf("%q gave %d and logged %q", bad, code, log.String())
		}
	}
	if _, err := bringUpWorker(t.Context(), env(map[string]string{keyConsole: "http://console:8080"}),
		reaped(t, image{node: os.Args[0]}), &lockedLog{}); err != nil {
		t.Fatalf("a valid http address was refused: %v", err)
	}
}

// @obligation AC-5
func TestAC5TheWorkerAddressFollowsBaoriWorkerPortAndUnsetMeansTheDefault(t *testing.T) {
	t.Setenv(helperKey, "exit")
	if got := imageFiles().workerBase; got != "http://127.0.0.1:4318" {
		t.Fatalf("the default worker address is %q", got)
	}
	get, _ := settingsEnv(t, map[string]string{keyWorkerPort: "9123"})
	img, err := bringUpWorker(t.Context(), get, imageFiles(), &lockedLog{})
	if err != nil || img.workerBase != "http://127.0.0.1:9123" {
		t.Fatalf("port 9123 gave %q and %v", img.workerBase, err)
	}
	if got := flagValue(guardArgs(get, img, loopbackGuard), "--worker"); got != "http://127.0.0.1:9123" {
		t.Fatalf("--worker is %q", got)
	}
	unset, _ := settingsEnv(t, nil)
	if img, err = bringUpWorker(t.Context(), unset, imageFiles(), &lockedLog{}); err != nil ||
		img.workerBase != "http://127.0.0.1:4318" {
		t.Fatalf("unset gave %q and %v", img.workerBase, err)
	}
}

// @obligation AC-5
func TestAC5APortOutsideZeroToSixtyFiveThousandStopsBootNamingTheSetting(t *testing.T) {
	t.Setenv(helperKey, "exit")
	for _, bad := range []string{"-1", "65536", "abc", "43.5", " 4318"} {
		img, addr := standIns(t)
		get, _ := settingsEnv(t, map[string]string{keyWorkerPort: bad, keyGuardAddr: addr})
		log := &lockedLog{}
		if code := run(t.Context(), get, img, log); code != exitRefused || !strings.Contains(log.String(), keyWorkerPort) {
			t.Fatalf("%q gave %d and logged %q", bad, code, log.String())
		}
	}
	for _, good := range []string{"1", "65535"} {
		get, _ := settingsEnv(t, map[string]string{keyWorkerPort: good})
		if _, err := bringUpWorker(t.Context(), get, imageFiles(), &lockedLog{}); err != nil {
			t.Fatalf("%q was refused: %v", good, err)
		}
	}
}

// portWorker makes the worker the bootstrap starts write this port file content once started, in place of the worker,
// so the test waits on the started process alone.
func portWorker(t *testing.T, file, content string) image {
	t.Helper()
	t.Setenv(helperKey, "port")
	t.Setenv(keyPortFile, file)
	t.Setenv(helperPortKey, content)
	img := imageFiles()
	img.node, img.tries, img.pause = os.Args[0], 400, 5*time.Millisecond
	return reaped(t, img)
}

// @obligation AC-6
// The stand-in worker writes its port only after start, so it writes once the stale file is gone, as a fresh start
// would; the stale 9999 is never trusted.
func TestAC6AStalePortFileIsRemovedAndTheWorkersFreshPortIsTrusted(t *testing.T) {
	get, file := settingsEnv(t, map[string]string{keyWorkerPort: "0"})
	if err := os.WriteFile(file, []byte("9999"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := bringUpWorker(t.Context(), get, portWorker(t, file, "40123\n"), &lockedLog{})
	if err != nil || got.workerBase != "http://127.0.0.1:40123" {
		t.Fatalf("the fresh port gave %q and %v", got.workerBase, err)
	}
}

// @obligation AC-6
func TestAC6AMissingPortFileFailsBootNamingTheFile(t *testing.T) {
	t.Setenv(helperKey, "exit")
	get, file := settingsEnv(t, map[string]string{keyWorkerPort: "0"})
	img, addr := standIns(t)
	log := &lockedLog{}
	get2 := func(key string) string {
		if key == keyGuardAddr {
			return addr
		}
		return get(key)
	}
	if code := run(t.Context(), get2, img, log); code != exitRefused || !strings.Contains(log.String(), file) ||
		!strings.Contains(log.String(), keyPortFile) {
		t.Fatalf("a missing port file gave %d and logged %q", code, log.String())
	}
}

// @obligation AC-6
func TestAC6OnlyAnIntegerFromOneToSixtyFiveThousandIsTrustedFromThePortFile(t *testing.T) {
	for _, bad := range []string{"0", "65536", "-5", "abc", "", "12 34"} {
		get, file := settingsEnv(t, map[string]string{keyWorkerPort: "0"})
		_, err := bringUpWorker(t.Context(), get, portWorker(t, file, bad), &lockedLog{})
		if err == nil || !strings.Contains(err.Error(), file) {
			t.Fatalf("%q was trusted or the error missed the file: %v", bad, err)
		}
	}
}
