package engine

import (
	"net/http"
	"slices"
	"testing"
)

const badName = "BAORI_X"

const policy = "sha256:1111111111111111111111111111111111111111111111111111111111111111"

// @obligation AC-4 EF-04
// TestEF04StartWithHandsTheSettingsToTheContainer proves StartWith sends the fixed template plus only the given
// BAORI_ settings as the container's environment, and that a bad setting reaches no engine call.
func TestEF04StartWithHandsTheSettingsToTheContainer(t *testing.T) {
	socket := newFakeSocket(t)
	socket.status["DELETE"] = http.StatusNotFound
	docker := New(socket.path, repo, "production", "r7")
	settings := map[string]string{"BAORI_TRUST_POLICY_DIGEST": policy, "BAORI_A": "1"}
	if err := docker.StartWith(spec(), settings); err != nil {
		t.Fatalf("start with settings failed: %v", err)
	}
	created := createdBodies(t, socket)
	if len(created) != 1 {
		t.Fatalf("start with settings did not create once: %+v", socket.calls)
	}
	env, _ := created[0]["Env"].([]any)
	want := []any{"BAORI_A=1", "BAORI_TRUST_POLICY_DIGEST=" + policy}
	if !slices.Equal(env, want) {
		t.Fatalf("the container was given %v, want %v", env, want)
	}
	delete(created[0], "Env")
	assertTemplate(t, created[0])
	before := len(socket.calls)
	for _, bad := range []map[string]string{
		{"PATH": "/tmp"}, {badName: ""}, {badName: "a b"}, {badName: "a\nLD_PRELOAD=x"}, {"baori_x": "1"},
	} {
		if docker.StartWith(spec(), bad) == nil {
			t.Fatalf("a bad setting was started: %v", bad)
		}
	}
	if len(socket.calls) != before {
		t.Fatalf("a bad setting reached the engine")
	}
}

// TestStartWithNoSettingsIsPlainStart proves StartWith with no settings sends no environment at all.
func TestStartWithNoSettingsIsPlainStart(t *testing.T) {
	socket := newFakeSocket(t)
	docker := New(socket.path, repo, "production", "r7")
	if err := docker.StartWith(spec(), nil); err != nil {
		t.Fatalf("start with no settings failed: %v", err)
	}
	for _, body := range createdBodies(t, socket) {
		assertTemplate(t, body)
	}
}
