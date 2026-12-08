package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

// @obligation AC-75
// TestAC75TheStandInRunsTheEnrolVectors proves the stand-in Egret moves with the egret package (C13): it reads the
// shared enrolment vectors and refuses, as enrol-refused, every request whose suite is missing or below its floor,
// while a request at or above the floor enrols. The stand-in holds no proof secret, so the proof cases are the Go
// egret package's to check.
func TestAC75TheStandInRunsTheEnrolVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "packages", "contract", "conformance", "signing", "enrol",
		"cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var kit struct {
		Cases []struct {
			Name    string             `json:"name"`
			Reason  string             `json:"reason"`
			Request egret.EnrolRequest `json:"request"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &kit); err != nil || len(kit.Cases) == 0 {
		t.Fatalf("reading the enrolment vectors: %v", err)
	}
	for _, c := range kit.Cases {
		env, _ := standInEnv(t)
		stand, err := newStandIn(lookup(env), time.Now)
		if err != nil {
			t.Fatal(err)
		}
		server := httptest.NewTLSServer(stand.routes())
		request := c.Request
		request.Code, _ = post(t, server, "/stand-in/codes", nil)[keyCode].(string)
		out := post(t, server, "/connector/enrol", request)
		refused := out[keyCode] == codeEnrolRefused
		if refused != (c.Reason == "below-floor") {
			t.Errorf("%s: got %v, want refused only below the floor", c.Name, out)
		}
		server.Close()
	}
}
