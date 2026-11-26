package builder

import (
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// @obligation AC-57
// TestDiskFloorAndScratch proves a state volume with one byte under 4 GiB free refuses a build with builder-disk-low
// before anything is made and exactly 4 GiB is enough, and a build whose scratch passes 4 GiB is killed, fails with
// builder-scratch-full and leaves no scratch, container or image.
func TestDiskFloorAndScratch(t *testing.T) {
	docker := newStandin(RuntimeGVisor)
	b := fixture(t, docker, "a")
	b.free = func(string) (uint64, error) { return 4<<30 - 1, nil }
	if _, err := b.Build(t.Context(), release("a"), digestOf("a")); !codeIs(err, CodeDiskLow) {
		t.Fatalf("under the floor got %v", err)
	}
	if docker.has("POST /volumes") {
		t.Fatal("a refused build made a scratch volume")
	}
	b.free = func(string) (uint64, error) { return 4 << 30, nil }
	if _, err := b.Build(t.Context(), release("a"), digestOf("a")); err != nil {
		t.Fatalf("exactly the floor got %v", err)
	}
	b.free = func(string) (uint64, error) { return 0, errors.New("no volume") }
	if _, err := b.Build(t.Context(), release("a"), digestOf("a")); err == nil {
		t.Fatal("an unreadable free space gave no error")
	}
	synctest.Test(t, func(t *testing.T) {
		docker := newStandin(RuntimeGVisor)
		name := "baori-build-" + strings.TrimPrefix(digestOf("a"), "sha256:")[:16]
		docker.behave = func(box string, _ []string) outcome {
			if box == name {
				docker.volumes[name] = 4<<30 + 1
			}
			return outcome{hang: true}
		}
		_, err := fixture(t, docker, "a").Build(t.Context(), release("a"), digestOf("a"))
		if !codeIs(err, CodeScratchFull) {
			t.Fatalf("a full scratch got %v", err)
		}
		if _, ok := docker.volumes[name]; ok || len(docker.images) != 0 || len(docker.boxes) != 0 {
			t.Fatalf("left behind: volumes %v, images %d, containers %d", docker.volumes, len(docker.images),
				len(docker.boxes))
		}
	})
}

// TestScratchUnderTheCapIsLeftRunning proves a scratch at exactly 4 GiB is measured and the build left to finish.
func TestScratchUnderTheCapIsLeftRunning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		docker := newStandin(RuntimeGVisor)
		hold := make(chan struct{})
		name := "baori-build-" + strings.TrimPrefix(digestOf("a"), "sha256:")[:16]
		docker.behave = func(box string, _ []string) outcome {
			if box == name {
				docker.volumes[name] = 4 << 30
			}
			does := okOutcome()
			does.hold = hold
			return does
		}
		done := make(chan error, 1)
		go func() {
			_, err := fixture(t, docker, "a").Build(t.Context(), release("a"), digestOf("a"))
			done <- err
		}()
		time.Sleep(time.Minute)
		synctest.Wait()
		close(hold)
		if err := <-done; err != nil {
			t.Fatalf("got %v", err)
		}
	})
}

// TestFreeBytesReadsTheVolume proves the free space of a real folder is read and a missing one is an error.
func TestFreeBytesReadsTheVolume(t *testing.T) {
	if free, err := FreeBytes(t.TempDir()); err != nil || free == 0 {
		t.Fatalf("got %d %v", free, err)
	}
	if _, err := FreeBytes("/no/such/folder/here"); err == nil {
		t.Fatal("a missing folder gave no error")
	}
}
