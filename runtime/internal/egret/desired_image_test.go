package egret

import (
	"encoding/json"
	"strings"
	"testing"
)

// @obligation AC-34
// TestDesiredStateLeavesOutTheImageOfASourceTarget proves a desired state with no image digest carries no
// image_digest key on the wire, never an empty string the schema refuses, and one with a digest carries it.
func TestDesiredStateLeavesOutTheImageOfASourceTarget(t *testing.T) {
	source, err := json.Marshal(DesiredState{Environment: envStaging})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(source), "image_digest") {
		t.Fatalf("a source target names an image: %s", source)
	}
	image := "sha256:" + strings.Repeat("a", 64)
	withImage, err := json.Marshal(DesiredState{Environment: envStaging, ImageDigest: image})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(withImage), `"image_digest":"`+image+`"`) {
		t.Fatalf("an image target lost its digest: %s", withImage)
	}
}
