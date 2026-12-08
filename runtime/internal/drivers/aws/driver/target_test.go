package driver_test

import (
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
)

func TestTheDeployTargetReadsTheNamedCredentialsSource(t *testing.T) {
	if made, err := driver.ForDeploy(nil, cryptojob.PublicKey{}, source); err != nil || made == nil {
		t.Fatalf("the deploy target gave %v", err)
	}
	if _, err := driver.ForDeploy(env(""), cryptojob.PublicKey{}, "AKIAVALUE"); err == nil {
		t.Fatal("a credentials value was taken as a source")
	}
	if driver.Target != "aws" {
		t.Fatal("the target is not named aws")
	}
}
