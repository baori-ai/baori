package engine_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/engine"
)

// TestSandboxLogsAreCappedOnTheHost proves every sandbox is created with the engine's local log driver and a size
// cap, so a build that prints without end cannot fill the host's disk.
//
// @obligation AC-56
func TestSandboxLogsAreCappedOnTheHost(t *testing.T) {
	fake := newCanned(map[string]answer{"POST /containers/create": {http.StatusCreated, `{"Id":"c1"}`}})
	if _, err := engine.Over(fake).Create(t.Context(), engine.Sandbox{Name: "b", Runtime: runsc}); err != nil {
		t.Fatal(err)
	}
	var body struct {
		HostConfig struct {
			LogConfig struct {
				Type   string            `json:"Type"`
				Config map[string]string `json:"Config"`
			} `json:"LogConfig"`
		} `json:"HostConfig"`
	}
	if err := json.Unmarshal(fake.bodies["POST /containers/create?name=b"], &body); err != nil {
		t.Fatal(err)
	}
	logs := body.HostConfig.LogConfig
	if logs.Type != "local" || logs.Config["max-size"] != "4m" || logs.Config["max-file"] != "2" {
		t.Fatalf("got log config %+v, want the local driver capped at 2 files of 4m", logs)
	}
}

// TestImagesAreTaggedAndNeverForcedOut proves an image is given a name with the tag call, and an image is removed by
// one name without force, so the engine keeps an image another name or a container uses.
//
// @obligation AC-27
func TestImagesAreTaggedAndNeverForcedOut(t *testing.T) {
	fake := newCanned(map[string]answer{"DELETE /images/": {http.StatusConflict, `{"message":"in use"}`}})
	client := engine.Over(fake)
	if err := client.TagImage(t.Context(), "sha256:ab", "baori-release-0123", "built"); err != nil {
		t.Fatal(err)
	}
	if err := client.RemoveImage(t.Context(), "baori-release-0123:built"); err == nil {
		t.Fatal("an image a container uses was taken as removed")
	}
	want := []string{
		"POST /images/sha256:ab/tag?repo=baori-release-0123&tag=built", "DELETE /images/baori-release-0123:built",
	}
	if !slices.Equal(fake.calls, want) || strings.Contains(strings.Join(fake.calls, " "), "force") {
		t.Fatalf("got calls %v, want %v", fake.calls, want)
	}
}
