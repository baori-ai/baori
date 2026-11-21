package aws

import "testing"

func TestTheGuardRefusesNothingOutsideATestRun(t *testing.T) {
	if err := (Settings{Region: "eu-west-1"}).guard(false, false); err != nil {
		t.Fatalf("outside a test run the empty endpoint was refused: %v", err)
	}
	if err := (Settings{Region: "eu-west-1"}).guard(true, true); err != nil {
		t.Fatalf("the layer 3 sandbox build was refused: %v", err)
	}
	if sandboxBuild {
		t.Fatal("the default build is the sandbox build")
	}
}
