package steptests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func get(t *testing.T, file string) (int, string) {
	t.Helper()
	recorder := httptest.NewRecorder()
	Handler(file).ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/step-tests", nil))
	return recorder.Code, recorder.Body.String()
}

func TestAC39TheGuardServesTheSavedStepTestResults(t *testing.T) {
	folder := t.TempDir()
	file := FileOf(filepath.Join(folder, "plans"))
	body := `{"results":[{"step":"classify","passed":2,"failed":0},{"step":"","passed":1,"failed":0},` +
		`{"step":"reply","passed":0,"failed":-1}]}`
	if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	status, text := get(t, file)
	var got answer
	if err := json.Unmarshal([]byte(text), &got); err != nil || status != http.StatusOK {
		t.Fatalf("status %d, body %s, err %v", status, text, err)
	}
	if len(got.Results) != 1 || got.Results[0] != (Result{Step: "classify", Passed: 2}) {
		t.Fatalf("results %+v", got.Results)
	}
}

func TestAC39NoResultsFileAnswersNoFeed(t *testing.T) {
	for _, file := range []string{
		filepath.Join(t.TempDir(), FileName),
		filepath.Join(t.TempDir(), "missing", FileName),
	} {
		status, text := get(t, file)
		if status != http.StatusOK || strings.TrimSpace(text) != `{}` {
			t.Fatalf("status %d, body %s", status, text)
		}
	}
}

func TestAC39ASavedEmptyListAnswersAnEmptyList(t *testing.T) {
	file := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(file, []byte(`{"results":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	status, text := get(t, file)
	if status != http.StatusOK || strings.TrimSpace(text) != `{"results":[]}` {
		t.Fatalf("status %d, body %s", status, text)
	}
}

func TestAC39ABrokenResultsFileAnswersASentence(t *testing.T) {
	folder := t.TempDir()
	broken := filepath.Join(folder, FileName)
	if err := os.WriteFile(broken, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	big := filepath.Join(folder, "big.json")
	if err := os.WriteFile(big, []byte(strings.Repeat(" ", maxSize+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	asDir := filepath.Join(folder, "dir.json")
	if err := os.Mkdir(asDir, 0o700); err != nil {
		t.Fatal(err)
	}
	notDir := filepath.Join(broken, FileName)
	for _, file := range []string{broken, big, asDir, notDir} {
		status, text := get(t, file)
		if status != http.StatusInternalServerError || !strings.Contains(text, "Run baori test again") {
			t.Fatalf("%s: status %d, body %s", file, status, text)
		}
	}
}
