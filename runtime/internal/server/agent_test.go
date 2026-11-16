package server_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
)

const refundRoute = "/api/agents/refund"

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func refundBytes(t *testing.T) []byte {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("../../../packages/contract/examples/refund"), "plan.json")
	if err != nil {
		t.Fatalf("reading the example plan: %v", err)
	}
	return data
}

type agentsAnswer struct {
	Agents      []server.Agent `json:"agents"`
	Mode        string         `json:"mode"`
	AllowRemote bool           `json:"allowRemote"`
}

func readAgents(t *testing.T, s *site) agentsAnswer {
	t.Helper()
	var answer agentsAnswer
	text := s.expectStatus(http.MethodGet, "/api/agents", "", http.StatusOK)
	if err := json.Unmarshal([]byte(text), &answer); err != nil {
		t.Fatalf("decoding %s: %v", text, err)
	}
	return answer
}

// The decoded plan lacks the white space after the value, such as the file's last newline, so it is held to the file's
// bytes without it; the whole answer is held to hold every byte of the file.
func TestTheAgentRouteAnswersThePlanBytesOfTheFileAndTheirDigest(t *testing.T) {
	s := newSite(t)
	data := refundBytes(t)
	answer := s.expectStatus(http.MethodGet, refundRoute, "", http.StatusOK)
	if !strings.Contains(answer, string(data)) {
		t.Errorf("the answer does not hold the file's bytes")
	}
	var detail struct {
		Digest  string            `json:"digest"`
		Module  string            `json:"module"`
		Samples []json.RawMessage `json:"samples"`
		Plan    json.RawMessage   `json:"plan"`
	}
	if err := json.Unmarshal([]byte(answer), &detail); err != nil {
		t.Fatalf("decoding: %v", err)
	}
	expect(t, "the digest", detail.Digest, sha256Hex(data))
	expect(t, "the module", detail.Module, "support")
	expect(t, "no samples", len(detail.Samples), 0)
	expect(t, "the plan", string(detail.Plan), string(bytes.TrimRight(data, "\n")))
}

func TestTheAgentListCarriesDigestModeAndAllowRemote(t *testing.T) {
	s := newSite(t)
	answer := readAgents(t, s)
	expect(t, "one agent", len(answer.Agents), 1)
	expect(t, "the module", answer.Agents[0].Module, "support")
	expect(t, "a digest", len(answer.Agents[0].Digest), 64)
	expect(t, "allow remote", answer.AllowRemote, false)
}

func TestTheDigestChangesWhenTheFileDoesAndAReloadIsAccepted(t *testing.T) {
	s := newSite(t)
	before := readAgents(t, s).Agents[0].Digest
	changed := strings.Replace(string(refundBytes(t)), `"title": "Refund"`, `"title": "Refund it"`, 1)
	s.files[refundFile] = &fstest.MapFile{Data: []byte(changed)}
	expect(t, "unchanged before a reload", readAgents(t, s).Agents[0].Digest, before)
	s.expectStatus(http.MethodPost, "/api/reload", "", http.StatusOK)
	after := readAgents(t, s).Agents[0]
	expect(t, "changed after a reload", after.Digest != before, true)
	expect(t, "the new title", after.Title, "Refund it")
}

func TestAnAgentNobodyLoadedIsAnsweredInASentence(t *testing.T) {
	s := newSite(t)
	answer := s.expectStatus(http.MethodGet, "/api/agents/nobody", "", http.StatusNotFound)
	expect(t, "the sentence", strings.Contains(answer, "no plan is loaded"), true)
}

func TestARefusedPlanThatIsNotJSONHasItsSentenceAndNoPlan(t *testing.T) {
	s := newSite(t)
	s.files["broken.json"] = &fstest.MapFile{Data: []byte(`{not json`)}
	s.expectStatus(http.MethodPost, "/api/reload", "", http.StatusOK)
	answer := s.expectStatus(http.MethodGet, "/api/agents/broken", "", http.StatusOK)
	var detail map[string]any
	if err := json.Unmarshal([]byte(answer), &detail); err != nil {
		t.Fatalf("decoding %s: %v", answer, err)
	}
	expect(t, "a refusal", detail["refused"] != nil, true)
	expect(t, "no plan", detail["plan"] == nil, true)
}

func sampleSite(t *testing.T, samples fs.FS) *server.Server {
	t.Helper()
	files := fstest.MapFS{refundFile: {Data: refundBytes(t)}}
	e := engine.New(engine.Options{Store: memory.New(), Hub: events.NewHub()})
	t.Cleanup(e.Close)
	plans := server.NewPlans(files, e.Check)
	if err := plans.Reload(); err != nil {
		t.Fatalf("loading: %v", err)
	}
	return server.New(server.Options{Engine: e, Plans: plans, Samples: samples, Mode: engine.ModeFakes})
}

func TestSamplesComeFromTheFolderForALoadedAgentOnly(t *testing.T) {
	s := newSiteServing(t, sampleSite(t, fstest.MapFS{refundFile: {Data: []byte(`[{"id":"t1"}]`)}}))
	answer := s.expectStatus(http.MethodGet, refundRoute, "", http.StatusOK)
	expect(t, "the sample", strings.Contains(answer, `"samples":[{"id":"t1"}]`), true)
	s.expectStatus(http.MethodGet, "/api/agents/other", "", http.StatusNotFound)
}

func TestASampleFileThatHoldsNoListGivesNone(t *testing.T) {
	s := newSiteServing(t, sampleSite(t, fstest.MapFS{refundFile: {Data: []byte(`{"id":"t1"}`)}}))
	answer := s.expectStatus(http.MethodGet, refundRoute, "", http.StatusOK)
	expect(t, "no samples", strings.Contains(answer, `"samples":[]`), true)
}

func newSiteServing(t *testing.T, api *server.Server) *site {
	t.Helper()
	web := httptest.NewServer(api.Handler())
	t.Cleanup(web.Close)
	return &site{t: t, url: web.URL}
}
