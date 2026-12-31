package builder

import (
	"regexp"
	"strings"
	"testing"
)

// landedUnknown is what the record says of a sandbox that runs neither on the engine's own kernel nor, as far as what
// it read tells, on gVisor. It fails closed as runc does.
const landedUnknown = "unknown"

// Only a line under one of the labels of look (s14_dockerproofs_test.go) is judged, so the text of the check, a file
// name and an error message, which carry none, never decide.
var (
	releaseRead = regexp.MustCompile(`(?m)^release: (\S+)`)
	namesGVisor = regexp.MustCompile(`(?m)^(?:release|version|proc|boot): (?i:.*gvisor)`)
)

// landing decides from what look printed and the engine's own kernel where a sandbox landed. It is gVisor only when
// the sandbox's kernel release was read and is not the engine's, as the builder's own guard asks, and the release, the
// version or a boot line names gVisor in any case. The engine's own kernel is runc, whatever its text says, and all
// else is unknown.
func landing(printed, host string) string {
	release := releaseRead.FindStringSubmatch(printed)
	host = strings.TrimSpace(host)
	switch {
	case release == nil || host == "":
		return landedUnknown
	case release[1] == host:
		return runtimeRunc
	case namesGVisor.MatchString(printed):
		return RuntimeGVisor
	default:
		return landedUnknown
	}
}

// @obligation AC-26
// TestLandingNeedsAnotherKernelThatNamesGVisor proves that the sandbox check of spike S14 takes a sandbox for gVisor
// only on a kernel other than the engine's own that names gVisor itself, and fails closed on all else.
func TestLandingNeedsAnotherKernelThatNamesGVisor(t *testing.T) {
	const host = "6.17.0-1010-azure"
	const ended = "dmesg ended with 0\n"
	for name, one := range map[string]struct {
		printed, host, want string
	}{
		"gVisor by dmesg": {
			"release: 4.4.0\nversion: #1 SMP\nproc: Linux version 4.4.0\nboot: [ 0.000000] Starting gVisor...\n" + ended,
			host, RuntimeGVisor,
		},
		"gVisor by release": {
			"release: 4.19.0-gvisor\nversion: #1 SMP\nproc: Linux version 4.19.0-gvisor\nboot: \n" + ended,
			host, RuntimeGVisor,
		},
		"gVisor by version": {"release: 4.4.0\nversion: #1 GVISOR\n" + ended, host, RuntimeGVisor},
		"gVisor by the version file": {
			"release: 4.4.0\nproc: Linux version 4.4.0 (gVisor)\n" + ended, host, RuntimeGVisor,
		},
		"runc with the host's kernel": {
			"release: " + host + "\nversion: #10 SMP\nproc: Linux version " + host + "\nboot: \ndmesg ended with 1\n",
			host, runtimeRunc,
		},
		"a host kernel with the word in its text": {
			"release: " + host + "\nversion: #10 gVisor\nboot: Starting gVisor...\n" + ended, host, runtimeRunc,
		},
		"a host kernel named gvisor": {"release: 6.1.0-gvisor\n" + ended, "6.1.0-gvisor\n", runtimeRunc},
		"an empty output":            {"", host, landedUnknown},
		"no release read":            {"release: \nboot: Starting gVisor...\n" + ended, host, landedUnknown},
		"no host kernel to compare":  {"release: 4.4.0\nboot: Starting gVisor...\n" + ended, "", landedUnknown},
		"an unknown kernel":          {"release: 5.10.0\nversion: #1 SMP\nboot: Booting\n" + ended, host, landedUnknown},
		"the word outside what was read": {
			"release: 5.10.0\ncat: /gvisor/version: No such file\nsh: gVisor: not found\n" + ended, host, landedUnknown,
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got := landing(one.printed, one.host); got != one.want {
				t.Fatalf("landed on %s, want %s, from:\n%s", got, one.want, one.printed)
			}
		})
	}
}
