package main

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// @obligation AC-6 EF-04
func TestAC6EF04ARuntimeWhoseDigestDiffersFromThePinIsRefused(t *testing.T) {
	b := newBench(t)
	good := b.pinOf(t, b.trusted, 1)
	otherDigest := good
	otherDigest.Runtime.Image = runtimeRepo + "@" + drivertest.Digest(9)
	otherRepository := good
	otherRepository.Connector.Image = "registry.example.test/someone/else@" + drivertest.Digest(101)
	byTag := good
	byTag.Runtime.Image = runtimeRepo + ":latest"
	cases := map[string]Pin{
		"a runtime digest the signed payload does not name": otherDigest,
		"a connector from another repository":               otherRepository,
		"a runtime named by tag":                            byTag,
		"a pin that names no runtime":                       {},
	}
	for name, pin := range cases {
		t.Run(name, func(t *testing.T) {
			b.pin(t, pin)
			result, code, _ := b.run(t, b.args(b.key()...))
			if code != exitRefused || result.Code != chain.CodeDeployPinMismatch || result.Step != StepPin ||
				result.Recover == "" {
				t.Fatalf("got %d %+v, want refused with %s", code, result, chain.CodeDeployPinMismatch)
			}
		})
	}
	b.env[PinFileKey] = filepath.Join(b.dir, "not-there.json")
	if result, _, _ := b.run(t, b.args(b.key()...)); result.Code != chain.CodeDeployPinMismatch {
		t.Fatalf("an unreadable pin file gave %+v", result)
	}
	b.env[PinFileKey] = b.file(t, "junk.json", []byte("{"))
	if result, _, _ := b.run(t, b.args(b.key()...)); result.Code != chain.CodeDeployPinMismatch {
		t.Fatalf("a junk pin file gave %+v", result)
	}
	if calls := b.seen(); len(calls) != 0 {
		t.Fatalf("a refused pin installed something: %v", calls)
	}
}

// @obligation AC-6 EF-04
func TestAC6EF04AnAWSBaseImageOtherThanThePinIsRefused(t *testing.T) {
	b := newBench(t)
	b.env["BAORI_AWS_BASE_IMAGE"] = runtimeRepo + "@" + drivertest.Digest(9)
	args := []string{targetFlag, "aws", "--account", "123456789012", "--region", "eu-west-3", "--credentials", "env"}
	result, code, _ := b.run(t, append(b.key(), args...))
	if code != exitRefused || result.Code != chain.CodeDeployPinMismatch {
		t.Fatalf("got %d %+v, want refused with %s", code, result, chain.CodeDeployPinMismatch)
	}
}

// @obligation AC-6 EF-04
func TestAC6EF04TheEmbeddedPinIsReadAndNeverFetchedByTag(t *testing.T) {
	var pin Pin
	if err := json.Unmarshal(embeddedPin, &pin); err != nil {
		t.Fatalf("the embedded runtime pin is not readable: %v", err)
	}
	if read, err := readPin(func(string) string { return "" }); err != nil || read.Runtime.Image != pin.Runtime.Image {
		t.Fatalf("with no local pin file deploy read %+v, %v, want the embedded pin", read, err)
	}
	if pin.Runtime.Image != "" {
		if _, _, err := imagesig.ParseRef(pin.Runtime.Image); err != nil {
			t.Fatalf("the embedded runtime is not named by digest: %v", err)
		}
	}
	tagged := drivers.ImageRef{Repository: runtimeRepo + ":latest"}
	if _, err := dockerEngine(func(string) string { return "" })(Flags{}, tagged); !errors.Is(err,
		imagesig.ErrTagOnly) {
		t.Fatalf("an image by tag gave %v, want ErrTagOnly before any engine is made", err)
	}
}
