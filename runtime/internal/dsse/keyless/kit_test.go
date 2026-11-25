package keyless_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/dsse/keyless"
)

const kitDir = "../../../../packages/contract/conformance/signing"

// kitIdentity is a pinned identity as the signing kit writes it.
type kitIdentity struct {
	Issuer     string            `json:"issuer"`
	SubjectURI string            `json:"subjectUri"`
	Claims     map[string]string `json:"claims"`
}

// kitCase is one keyless or refresh case of the signing kit.
type kitCase struct {
	Name        string      `json:"name"`
	Kind        string      `json:"kind"`
	PayloadType string      `json:"payload_type"`
	File        string      `json:"file"`
	Root        string      `json:"root"`
	Current     string      `json:"current"`
	Identity    kitIdentity `json:"identity"`
	Now         string      `json:"now"`
	Verdict     string      `json:"verdict"`
	Code        string      `json:"code"`
	Criteria    string      `json:"criteria"`
}

func readKit(t *testing.T) []kitCase {
	t.Helper()
	var index struct {
		Cases []kitCase `json:"cases"`
	}
	if err := json.Unmarshal(readKitFile(t, "index.json"), &index); err != nil {
		t.Fatalf("reading the signing kit: %v", err)
	}
	return index.Cases
}

func readKitFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(kitDir, filepath.FromSlash(name)))
	if err != nil {
		t.Fatalf("reading kit file %s: %v", name, err)
	}
	return data
}

func loadRoot(t *testing.T, name string) *keyless.TrustedRoot {
	t.Helper()
	root, err := keyless.LoadTrustedRoot(readKitFile(t, name))
	if err != nil {
		t.Fatalf("loading kit root %s: %v", name, err)
	}
	return root
}

func at(t *testing.T, text string) time.Time {
	t.Helper()
	now, err := time.Parse(time.RFC3339, text)
	if err != nil {
		t.Fatalf("reading the time %q: %v", text, err)
	}
	return now
}

func codeOf(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		return ""
	}
	var refusal *dsse.Refusal
	if !errors.As(err, &refusal) {
		t.Fatalf("got %v, want a *dsse.Refusal", err)
	}
	return string(refusal.Code)
}

// kitVerdict runs one keyless or refresh case and returns its refusal code, or "" when it is accepted.
func kitVerdict(t *testing.T, c kitCase) string {
	t.Helper()
	now := at(t, c.Now)
	if c.Kind == "refresh" {
		next, err := loadRoot(t, c.Current).Refresh(readKitFile(t, c.File), now)
		if err == nil && next == nil {
			t.Errorf("kit case %s: Refresh accepted without a root", c.Name)
		}
		return codeOf(t, err)
	}
	id := keyless.Identity{Issuer: c.Identity.Issuer, SubjectURI: c.Identity.SubjectURI, Claims: c.Identity.Claims}
	v := keyless.NewVerifier(loadRoot(t, c.Root), id, func() time.Time { return now })
	payload, err := v.Verify(readKitFile(t, c.File), dsse.PayloadType(c.PayloadType))
	if err != nil && payload != nil {
		t.Errorf("kit case %s: a refusal returned payload bytes", c.Name)
	}
	return codeOf(t, err)
}

// runKitCases runs the named keyless and refresh cases of the shared signing kit, or every one when none is named.
func runKitCases(t *testing.T, names ...string) int {
	t.Helper()
	ran := 0
	for _, c := range readKit(t) {
		if c.Kind != "keyless" && c.Kind != "refresh" || len(names) > 0 && !slices.Contains(names, c.Name) {
			continue
		}
		ran++
		if got := kitVerdict(t, c); got != c.Code {
			t.Errorf("kit case %s (%s): Go gives %q, the kit expects %q", c.Name, c.Criteria, got, c.Code)
		}
	}
	if len(names) > 0 && ran != len(names) {
		t.Errorf("the signing kit holds %d of the cases %q", ran, names)
	}
	return ran
}

// @obligation AC-33
func TestTSKitKeylessCasesVerifyInGo(t *testing.T) {
	if ran := runKitCases(t); ran == 0 {
		t.Fatal("AC-33: the signing kit holds no keyless or refresh case")
	}
}
