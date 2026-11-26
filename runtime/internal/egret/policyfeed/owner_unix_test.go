//go:build unix

package policyfeed

import (
	"io/fs"
	"os"
	"syscall"
	"testing"
	"time"
)

type fakeInfo struct{ sys any }

func (f fakeInfo) Name() string       { return "policy-feed.json" }
func (f fakeInfo) Size() int64        { return 0 }
func (f fakeInfo) Mode() fs.FileMode  { return 0o600 }
func (f fakeInfo) ModTime() time.Time { return time.Time{} }
func (f fakeInfo) IsDir() bool        { return false }
func (f fakeInfo) Sys() any           { return f.sys }

// @obligation UE-07
// @obligation AC-12
// TestUE07AFileOfAnotherUIDIsRefused proves a file owned by another uid, or whose owner does not read, is not ours.
func TestUE07AFileOfAnotherUIDIsRefused(t *testing.T) {
	uid := os.Getuid()
	if !ownedByUs(fakeInfo{sys: &syscall.Stat_t{Uid: uint32(uid)}}) { //nolint:gosec // a uid fits in uint32
		t.Fatal("got our own file refused")
	}
	if ownedByUs(fakeInfo{sys: &syscall.Stat_t{Uid: uint32(uid + 1)}}) { //nolint:gosec // a uid fits in uint32
		t.Fatal("got a file of another uid accepted")
	}
	if ownedByUs(fakeInfo{}) {
		t.Fatal("got a file with no owner accepted")
	}
}
