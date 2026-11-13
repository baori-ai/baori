package main

import (
	"context"
	"os"
	"os/exec"
	"testing"
)

func TestAC24TheGuardBuildsAsOneStaticBinaryWithoutCgo(t *testing.T) {
	build := exec.CommandContext(context.Background(), "go", "build", "-o", "/dev/null", ".")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if said, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the guard does not build with CGO_ENABLED=0: %v\n%s", err, said)
	}
}
