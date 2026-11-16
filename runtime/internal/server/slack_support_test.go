package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/channels/slack"
	"github.com/baori-ai/baori/runtime/internal/channels/teams"
	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

// The sentinels a leak test looks for: the bot token and the signing secret of the fake connection.
const (
	signingSentinel = "slack-signing-sentinel-7f3a"
	botSentinel     = "fake-key-bot-token-sentinel-9c2e"
	saraSlack       = "U01SUPPORT1"
	mayaSlack       = "U02FINANCE1"
	kimSlack        = "U03WAREHOUSE"
	nobodySlack     = "U09NOBODY1"
	postedCard      = "posted"
	failedCard      = "failed"
	saraName        = "sara"
	refundChannel   = "#refund-approvals"
	slackChannel    = "slack"
	unmappedReason  = "unmapped"
	signingEnv      = "SLACK_SIGNING_SECRET"
)

const approversFile = `{"format":1,"people":{
"kim":{"roles":["warehouse"],"channels":{"slack":"U03WAREHOUSE"}},
"maya":{"roles":["finance"],"channels":{"slack":"U02FINANCE1"}},
"sara":{"roles":["support-lead"],"channels":{"slack":"U01SUPPORT1"}}}}`

// shape changes the example refund plan's largeRefund step and the plan before a site serves it.
type shape struct {
	risk      string
	approvers []string
	fake      bool
	driver    func(*slack.Fake) channels.Driver
	keyed     bool
	teams     *teams.Fake
}

// slackSite is the example refund plan with its large refund approval naming the Slack channel beside the console,
// the Slack fake as the channel and the real answers entry, on a clock the test moves.
type slackSite struct {
	*site
	clock     *movedClock
	fake      *slack.Fake
	teams     *teams.Fake
	cards     *channels.Service
	approvers string
	logs      *lockedBuffer
}

type lockedBuffer struct {
	mu   sync.Mutex
	data bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.data.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.data.String()
}

func slackPlan(t *testing.T, sh shape) []byte {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("../../../packages/contract/examples/refund"), "plan.json")
	if err != nil {
		t.Fatal(err)
	}
	var p map[string]any
	if err := json.Unmarshal(data, &p); err != nil {
		t.Fatal(err)
	}
	if sh.risk != "" {
		p["risk"] = sh.risk
	}
	for _, step := range p["steps"].([]any) {
		s := step.(map[string]any)
		if s["id"] != "largeRefund" {
			continue
		}
		s["via"] = map[string]any{"email": true, slackChannel: refundChannel}
		if sh.teams != nil {
			s["via"].(map[string]any)[teamsChannel] = teamsThread
		}
		if len(sh.approvers) > 0 {
			s["approvers"], s["count"] = sh.approvers, len(sh.approvers)
		}
	}
	out, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func newSlackSite(t *testing.T, sh shape) *slackSite {
	t.Helper()
	s := &slackSite{
		site: &site{
			t: t, stub: workertest.New(), store: memory.New(),
			files: fstest.MapFS{refundFile: {Data: slackPlan(t, sh)}},
		},
		clock: &movedClock{}, fake: slack.NewFake(), teams: sh.teams, logs: &lockedBuffer{},
		approvers: filepath.Join(t.TempDir(), "approvers.json"),
	}
	s.writeApprovers(approversFile)
	logger := slog.New(slog.NewTextHandler(s.logs, nil))
	s.cards = s.channelsOf(sh, logger)
	s.hub = events.NewHub()
	s.engine = engine.New(engine.Options{
		Approvers: approvers.File{Path: s.approvers},
		Store:     s.store, Worker: s.stub, Hub: s.hub, Clock: s.clock, Logger: logger, Channels: s.cards,
		Memory: shopMemory(), Knowledge: shopKnowledge(),
	})
	t.Cleanup(s.engine.Close)
	plans := server.NewPlans(s.files, s.engine.Check)
	if err := plans.Reload(); err != nil {
		t.Fatal(err)
	}
	s.server = server.New(server.Options{
		Door: s.frontOf(sh), Entries: refundRoutes(t), Engine: s.engine, Store: s.store, Hub: s.hub, Plans: plans,
		Logger: logger, Clock: s.clock, Env: secretEnv,
		Answers: s.cards.Desk(s.engine, approvers.File{Path: s.approvers}), Mode: engine.ModeFakes,
	})
	web := httptest.NewServer(s.server.Handler())
	t.Cleanup(web.Close)
	s.url = web.URL
	scriptRefund(s.stub)
	s.stub.On("", workertestOutput(refundOutput(true)))
	return s
}

func (s *slackSite) channelsOf(sh shape, logger *slog.Logger) *channels.Service {
	fakeSecret := ""
	if sh.fake {
		fakeSecret = signingSentinel
	}
	var driver channels.Driver = s.fake
	if sh.driver != nil {
		driver = sh.driver(s.fake)
	}
	signings := map[string]channels.Signing{slackChannel: {Scheme: slackChannel, Secret: signingEnv}}
	drivers := map[string]channels.Driver{slackChannel: driver}
	if sh.teams != nil {
		drivers[teamsChannel] = sh.teams
		signings[teamsChannel] = channels.Signing{Scheme: teamsChannel, Secret: teamsAppEnv, Keys: sh.teams.Keys}
	}
	return channels.New(channels.Options{
		Store: s.store, Drivers: drivers, Console: "http://127.0.0.1:4317",
		Clock: s.clock, Logger: logger, Signings: signings, Env: secretEnv, FakeSecret: fakeSecret,
	})
}

// frontOf is the door of a keyed site, with the shared test keys; nil is the default door with the dev key only.
func (s *slackSite) frontOf(sh shape) *door.Door {
	if !sh.keyed {
		return nil
	}
	keyPath, made := keysFile(s.t, s.t.TempDir())
	s.keys = made
	return &door.Door{Keys: keys.NewStore(keyPath), Limiter: door.NewLimiter()}
}

func secretEnv(key string) string {
	if key == signingEnv {
		return signingSentinel
	}
	if key == "SLACK_BOT_TOKEN" {
		return botSentinel
	}
	if key == teamsAppEnv {
		return teamsApp
	}
	return ""
}

func (s *slackSite) writeApprovers(text string) {
	s.t.Helper()
	if err := os.WriteFile(s.approvers, []byte(text), 0o600); err != nil {
		s.t.Fatal(err)
	}
}

// waiting starts a refund and gives its run and the approval it waits on.
func (s *slackSite) waiting() (string, store.Approval) {
	s.t.Helper()
	runID := s.startRefund()
	s.settle()
	approval, err := s.store.Approval(s.pendingID())
	if err != nil {
		s.t.Fatal(err)
	}
	return runID, approval
}

// pressAs sends a press over the signed answers entry, signed now, and waits for what follows it.
func (s *slackSite) pressAs(press channels.Press) (int, string) {
	s.t.Helper()
	body := slack.Body(press)
	return s.post(slack.Sign(signingSentinel, s.clock.Now(), body), body)
}

func (s *slackSite) post(header http.Header, body []byte) (int, string) {
	s.t.Helper()
	return s.postTo("/webhooks/slack/answers", header, body)
}

func (s *slackSite) postTo(path string, header http.Header, body []byte) (int, string) {
	s.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, s.url+path, bytes.NewReader(body))
	if err != nil {
		s.t.Fatal(err)
	}
	req.Header = header
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer closeBody(resp)
	data, _ := io.ReadAll(resp.Body)
	s.settle()
	return resp.StatusCode, string(data)
}

// settle waits for the runs and the channels until neither has work left that the other started.
func (s *slackSite) settle() {
	for range 2 {
		s.engine.Wait()
		s.cards.Wait()
	}
}

func button(kind, user string, approval store.Approval) channels.Press {
	return channels.Press{
		Kind: kind, User: user, Approval: approval.ID, Revision: approval.Revision, Trigger: "t1",
		Ref: "C0FAKE:1793714400.000001",
	}
}

// named lists the values of the events of a run by name.
func (s *slackSite) named(runID, name string) []map[string]any {
	s.t.Helper()
	all, err := s.store.Events(runID, 0)
	if err != nil {
		s.t.Fatal(err)
	}
	found := []map[string]any{}
	for _, e := range all {
		if e.Name == name {
			found = append(found, e.Value)
		}
	}
	return found
}

// sent lists the fake's calls of one Slack method, their bodies as text.
func (s *slackSite) sent(method string) []string {
	bodies := []string{}
	for _, call := range s.fake.Sent() {
		if call.Method == method {
			bodies = append(bodies, string(call.Body))
		}
	}
	return bodies
}

func (s *slackSite) answers(id string) int {
	s.t.Helper()
	approval, err := s.store.Approval(id)
	if err != nil {
		s.t.Fatal(err)
	}
	return len(approval.Answers)
}

func (s *slackSite) refusals(runID string) []string {
	reasons := []string{}
	for _, value := range s.named(runID, events.NameApprovalAnswerRefused) {
		reasons = append(reasons, value["reason"].(string))
	}
	return reasons
}

func hasText(bodies []string, words string) bool {
	for _, body := range bodies {
		if strings.Contains(body, words) {
			return true
		}
	}
	return false
}

func (s *slackSite) moveTo(at time.Time) {
	s.clock.moved.Store(int64(at.Sub(time.UnixMilli(1793714400000))))
}
