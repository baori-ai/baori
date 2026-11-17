package registration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/registration"
)

const (
	hookHost    = "api.stripe.com"
	hookName    = "billing"
	hookKey     = "STRIPE_API_KEY"
	hookKeyText = "sk_test_planted-api-key"
	hookSigning = "STRIPE_WEBHOOK_SECRET"
	hookIssued  = "whsec_planted-issued-secret"
	hookOld     = "whsec_planted-old-secret"
	hookAddress = "https://guard.example/webhooks/billing"
	hookMoved   = "https://old-guard.example/webhooks/billing"
	hookEvents  = "invoice.paid,charge.refunded"
	hookList    = "/v1/webhook_endpoints"
	hookRecipe  = `{"server":"https://api.stripe.com","list":{"method":"GET","path":"/v1/webhook_endpoints?limit=100"},` +
		`"create":{"method":"POST","path":"/v1/webhook_endpoints"},` +
		`"update":{"method":"POST","path":"/v1/webhook_endpoints/{id}"},"items":"data","encoding":"form",` +
		`"address":"url","events":"enabled_events","id":"id","secret":"secret","scope":"Webhook Endpoints: Write"}`
	emptyList       = `{"data":[]}`
	hookDriver      = "stripe"
	addressFlag     = "--address"
	recipeFlag      = "--recipe"
	connectionFlag  = "--connection"
	connectionsFlag = "--connections"
)

// hookProject is a project holding one Stripe connection, its env file, and the fixture Stripe it registers with.
type hookProject struct {
	t       *testing.T
	api     *vendortest.Server
	file    string
	envFile string
	person  bool
	seen    []vendortest.Seen
}

func newHookProject(t *testing.T) *hookProject {
	t.Helper()
	dir := t.TempDir()
	return &hookProject{t: t, file: filepath.Join(dir, "connections.json"), envFile: filepath.Join(dir, ".env")}
}

func (p *hookProject) write() {
	connection := connections.Connection{
		Driver: hookDriver, Hosts: []string{hookHost}, Server: "https://" + hookHost, Settings: map[string]any{},
		Env: []connections.EnvKey{{Setting: "key", Key: hookKey}, {Setting: "webhookSecret", Key: hookSigning}},
	}
	if p.person {
		connection.SignIn = &connections.SignIn{Kind: connections.SignInPerson}
	}
	data, _ := json.Marshal(connections.Table{Format: 1, Connections: map[string]connections.Connection{
		hookName: connection,
	}})
	if err := os.WriteFile(p.file, data, 0o600); err != nil {
		p.t.Fatal(err)
	}
}

// run runs one `guard webhooks` verb and gives its JSON line, or the error.
func (p *hookProject) run(verb string, answers ...vendortest.Answer) (registration.State, string, error) {
	p.t.Helper()
	p.write()
	p.api = vendortest.New(hookHost)
	defer func() {
		p.seen = append(p.seen, p.api.Seen()...)
		p.api.Close()
	}()
	p.api.Script(answers...)
	fence := connections.Fence{
		Resolver: vendortest.NewResolver().Answer(hookHost, "203.0.113.40"),
		Dial:     p.api.Dial, Roots: p.api.Roots(),
	}
	var out bytes.Buffer
	args := []string{
		verb, connectionsFlag, p.file, connectionFlag, hookName, addressFlag, hookAddress,
		"--events", hookEvents, recipeFlag, hookRecipe, "--env-file", p.envFile, "--secret-key", hookSigning,
	}
	env := func(key string) string { return map[string]string{hookKey: hookKeyText}[key] }
	err := registration.Run(context.Background(), args, &out, env, fence)
	var state registration.State
	if err == nil {
		_ = json.Unmarshal(out.Bytes(), &state)
	}
	return state, out.String(), err
}

func (p *hookProject) creates() int {
	count := 0
	for _, seen := range p.seen {
		if seen.Method == http.MethodPost && seen.Path == hookList {
			count++
		}
	}
	return count
}

func endpoint(address string, events ...string) string {
	listed, _ := json.Marshal(events)
	return `{"data":[{"id":"we_1","url":"` + address + `","enabled_events":` + string(listed) + `}]}`
}

func created() vendortest.Answer {
	return vendortest.Answer{Body: `{"id":"we_1","url":"` + hookAddress + `","secret":"` + hookIssued + `"}`}
}

func noSecretIn(t *testing.T, texts ...string) {
	t.Helper()
	for _, text := range texts {
		for _, planted := range []string{hookIssued, hookOld, hookKeyText} {
			if strings.Contains(text, planted) {
				t.Fatalf("a planted secret reached the answer: %s", text)
			}
		}
	}
}

func envText(t *testing.T, file string) string {
	t.Helper()
	data, _ := os.ReadFile(filepath.Clean(file))
	return string(data)
}

func registered(t *testing.T, state registration.State, line string, err error, created bool) {
	t.Helper()
	noSecretIn(t, line)
	if err != nil || state.State != registration.StateRegistered || state.Created != created || state.Updated {
		t.Fatalf("got %+v %v", state, err)
	}
}

func TestAC43TD01M7GM4DConnectRegistersWebhookWithoutDuplicate(t *testing.T) {
	p := newHookProject(t)
	first, line, err := p.run(registration.VerbRegister, vendortest.Answer{Body: emptyList}, created())
	registered(t, first, line, err, true)
	if !first.Stored || !strings.Contains(envText(t, p.envFile), hookSigning+"="+hookIssued) {
		t.Fatal("the secret Stripe issued was not kept under the connection's signing secret key")
	}
	listed := endpoint(hookAddress, "invoice.paid", "charge.refunded")
	again, line, err := p.run(registration.VerbRegister, vendortest.Answer{Body: listed})
	registered(t, again, line, err, false)
	if p.creates() != 1 {
		t.Fatalf("connect twice created %d registrations", p.creates())
	}
	sent := p.seen[1]
	if sent.Header.Get("Authorization") != "Bearer "+hookKeyText ||
		!strings.Contains(string(sent.Body), "enabled_events%5B%5D=invoice.paid") {
		t.Fatalf("the create call was not signed with the connection's key or named no events: %+v", sent)
	}
	state, line, err := p.run(registration.VerbState, vendortest.Answer{Body: endpoint(hookAddress, "*")})
	registered(t, state, line, err, false)
}

func TestAC42AVendorThatIssuesANewSecretOnRegistrationMovesTheOldValueToPrevious(t *testing.T) {
	p := newHookProject(t)
	stale := hookSigning + "=" + hookOld + "\n" + hookSigning + "_PREVIOUS_UNTIL=2020-01-01\nOTHER=1\n"
	if err := os.WriteFile(p.envFile, []byte(stale), 0o600); err != nil {
		t.Fatal(err)
	}
	state, line, err := p.run(registration.VerbRegister, vendortest.Answer{Body: emptyList}, created())
	if err != nil || !state.Stored {
		t.Fatalf("got %+v %v", state, err)
	}
	noSecretIn(t, line)
	kept := envText(t, p.envFile)
	for _, want := range []string{hookSigning + "=" + hookIssued, hookSigning + "_PREVIOUS=" + hookOld, "OTHER=1"} {
		if !strings.Contains(kept, want) {
			t.Fatalf("the env file lost %s:\n%s", want, kept)
		}
	}
	if strings.Contains(kept, "_PREVIOUS_UNTIL") {
		t.Fatal("an end date left from an earlier rotation would end this one early")
	}
	if info, _ := os.Stat(p.envFile); info.Mode().Perm() != 0o600 {
		t.Fatalf("the env file is readable by others: %v", info.Mode())
	}
}

func TestAC44DoctorReportsDriftAndARefusalNamesTheMissingScope(t *testing.T) {
	p := newHookProject(t)
	missing, _, _ := p.run(registration.VerbState, vendortest.Answer{Body: endpoint(hookAddress, "invoice.paid")})
	if missing.State != registration.StateDrift || strings.Join(missing.Missing, ",") != "charge.refunded" {
		t.Fatalf("a registration missing an event: %+v", missing)
	}
	listed := endpoint(hookMoved, "invoice.paid", "charge.refunded")
	moved, _, _ := p.run(registration.VerbState, vendortest.Answer{Body: listed})
	if moved.State != registration.StateDrift || moved.OldAddress != hookMoved {
		t.Fatalf("a registration at an old address: %+v", moved)
	}
	fixed, _, _ := p.run(registration.VerbRegister, vendortest.Answer{Body: endpoint(hookMoved, "invoice.paid")},
		vendortest.Answer{Body: `{"id":"we_1"}`})
	last := p.seen[len(p.seen)-1]
	if !fixed.Updated || p.creates() != 0 || last.Path != hookList+"/we_1" {
		t.Fatalf("connect did not update the registration found at the old address: %+v %+v", fixed, last)
	}
	forbidden := vendortest.Answer{Status: http.StatusForbidden, Body: `{"error":{}}`}
	refused, _, _ := p.run(registration.VerbRegister, forbidden)
	if refused.State != registration.StateRefused || refused.Scope != "Webhook Endpoints: Write" {
		t.Fatalf("a refusal did not name the scope: %+v", refused)
	}
}

func TestAC45AFailedOrRefusedRegistrationSavesNothing(t *testing.T) {
	p := newHookProject(t)
	failed, line, _ := p.run(registration.VerbRegister, vendortest.Answer{Body: emptyList},
		vendortest.Answer{Status: http.StatusInternalServerError, Body: `{"secret":"` + hookIssued + `"}`})
	if failed.State != registration.StateFailed || failed.Status != http.StatusInternalServerError {
		t.Fatalf("a failed create: %+v", failed)
	}
	noSecretIn(t, line)
	if _, err := os.Stat(p.envFile); err == nil {
		t.Fatal("a failed registration wrote the env file")
	}
	dropped, _, _ := p.run(registration.VerbRegister, vendortest.Answer{Drop: true})
	if dropped.State != registration.StateFailed {
		t.Fatalf("an unanswered list: %+v", dropped)
	}
	notJSON, _, _ := p.run(registration.VerbState, vendortest.Answer{Body: "<html>"})
	if notJSON.State != registration.StateFailed {
		t.Fatalf("an answer that is not JSON: %+v", notJSON)
	}
}

func TestAC45AnIssuedSecretThatCannotBeKeptAndAPersonConnectionRegisterNothing(t *testing.T) {
	p := newHookProject(t)
	p.envFile = filepath.Join(p.envFile, "missing", ".env")
	unkept, _, _ := p.run(registration.VerbRegister, vendortest.Answer{Body: emptyList}, created())
	if unkept.State != registration.StateFailed || unkept.Stored {
		t.Fatalf("an issued secret that could not be kept showed registered: %+v", unkept)
	}
	p.person = true
	if _, _, err := p.run(registration.VerbRegister); err == nil || !strings.Contains(err.Error(), "paste the address") {
		t.Fatalf("a person connection: %v", err)
	}
}

func TestAC45TheWebhooksVerbRefusesWhatItCannotRegister(t *testing.T) {
	var out bytes.Buffer
	env := func(string) string { return "" }
	cases := [][]string{
		{},
		{"delete"},
		{registration.VerbState, "--unknown-flag"},
		{registration.VerbState, connectionFlag, hookName},
		{registration.VerbState, connectionFlag, hookName, addressFlag, hookAddress, recipeFlag, `{"server":""}`},
		{registration.VerbState, connectionFlag, hookName, addressFlag, hookAddress, recipeFlag, "{"},
		{
			registration.VerbState, connectionFlag, hookName, addressFlag, hookAddress, recipeFlag,
			strings.Replace(hookRecipe, `"form"`, `"xml"`, 1),
		},
		{
			registration.VerbState, connectionFlag, hookName, addressFlag, hookAddress, recipeFlag, hookRecipe,
			connectionsFlag, filepath.Join(t.TempDir(), "none.json"),
		},
	}
	for _, args := range cases {
		if err := registration.Run(context.Background(), args, &out, env, connections.Fence{}); err == nil {
			t.Errorf("%v was taken", args)
		}
	}
	p := newHookProject(t)
	p.write()
	unknown := []string{
		registration.VerbState, connectionsFlag, p.file, connectionFlag, "other", addressFlag, hookAddress,
		recipeFlag, hookRecipe,
	}
	if err := registration.Run(context.Background(), unknown, &out, env, connections.Fence{}); err == nil {
		t.Error("an unknown connection was taken")
	}
	unset := []string{
		registration.VerbState, connectionsFlag, p.file, connectionFlag, hookName, addressFlag, hookAddress,
		recipeFlag, hookRecipe,
	}
	if err := registration.Run(context.Background(), unset, &out, env, connections.Fence{}); err == nil ||
		strings.Contains(err.Error(), hookKeyText) {
		t.Errorf("a connection whose key is not set: %v", err)
	}
}
