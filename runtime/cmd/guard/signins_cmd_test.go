package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/events"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/signin"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

const (
	calendarName = "calendar"
	driveName    = "drive"
	refreshEnv   = "TEST_REFRESH_TOKEN"
	refreshValue = "canary-refresh-token-77aa"
	bobActor     = "bob"
	annActor     = "ann"
	guardConsole = "https://guard.example"
)

type signInProject struct {
	t    *testing.T
	args []string
	env  map[string]string
}

func newSignInProject(t *testing.T, removed bool) *signInProject {
	t.Helper()
	dir := t.TempDir()
	person := func() *connections.SignIn {
		return &connections.SignIn{ //nolint:gosec // a test address, not a credential
			Kind: connections.SignInPerson, Authorize: "https://accounts.example/auth",
			Token: "https://accounts.example/token", Scopes: []string{"read"},
		}
	}
	none := []connections.EnvKey{}
	table := connections.Table{Format: 1, Connections: map[string]connections.Connection{
		calendarName: {
			Driver: calendarName, Hosts: []string{"accounts.example"}, SignIn: person(), EndUser: true, Env: none,
			Settings: map[string]any{},
		},
		"keyed": {Driver: "keyed", Hosts: []string{"api.example"}, Env: none, Settings: map[string]any{}},
	}}
	if !removed {
		table.Connections[driveName] = connections.Connection{
			Driver: driveName, Hosts: []string{"accounts.example"}, SignIn: person(), Env: none, Settings: map[string]any{},
		}
	}
	data, _ := json.Marshal(table)
	path := filepath.Join(dir, "connections.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return &signInProject{
		t: t, env: map[string]string{memoryrules.KeyEnv: strings.Repeat("01", 32), refreshEnv: refreshValue},
		args: []string{
			"--store", filepath.Join(dir, "storage", "baori.db"), "--store-config", filepath.Join(dir, "none.json"),
			"--connections", path, "--console", guardConsole,
		},
	}
}

func (p *signInProject) run(verb string, extra ...string) (map[string]any, error) {
	p.t.Helper()
	var out bytes.Buffer
	args := append([]string{"sign-in", verb}, append(append([]string{}, p.args...), extra...)...)
	err := runStore(context.Background(), args, &out, func(key string) string { return p.env[key] })
	var line map[string]any
	if err == nil {
		if decode := json.Unmarshal(out.Bytes(), &line); decode != nil {
			p.t.Fatalf("not one JSON line: %q", out.String())
		}
	}
	return line, err
}

func (p *signInProject) must(verb string, extra ...string) map[string]any {
	p.t.Helper()
	line, err := p.run(verb, extra...)
	if err != nil {
		p.t.Fatal(err)
	}
	return line
}

func TestAC55AC48TheOwnerKeepsATokenAndDoctorReadsEachConnectionsState(t *testing.T) {
	p := newSignInProject(t, false)
	states := p.must("states")
	if states["redirect"] != "https://guard.example/sign-in/back" {
		t.Fatalf("the redirect address to register is listed, got %v", states["redirect"])
	}
	drive := stateIn(states, driveName)
	if drive["state"] != "needs-sign-in" ||
		!strings.HasPrefix(drive["address"].(string), "https://guard.example/sign-in/start?link=") {
		t.Fatalf("AC-48 a connection not signed in needs sign-in with its address, got %v", drive)
	}
	if one := p.must("state", "--connection", driveName); one["state"] != "needs-sign-in" || one["address"] != nil {
		t.Fatalf("AC-50 a waiting caller reads the state with no new link, got %v", one)
	}
	p.must("keep", "--connection", driveName, "--token-env", refreshEnv)
	keptAndHidden(t, p)
}

func keptAndHidden(t *testing.T, p *signInProject) {
	t.Helper()
	for _, verb := range []string{"states", "counts", "list"} {
		text, _ := json.Marshal(p.must(verb, "--connection", calendarName))
		if strings.Contains(string(text), refreshValue) {
			t.Fatalf("%s showed the kept token", verb)
		}
	}
	if drive := stateIn(p.must("states"), driveName); drive["state"] != "expiring" || drive["expires"] == nil {
		t.Fatalf("AC-55 a kept token is renewed at the first call, so it shows expiring, got %v", drive)
	}
	if _, err := p.run("keep", "--connection", "keyed", "--token-env", refreshEnv); err == nil {
		t.Fatal("a connection with no person sign-in keeps nothing")
	}
}

func TestAC58AC68AC40CountsHoldNamesAndNumbersTheListIsPagedAndTheOwnerWithdraws(t *testing.T) {
	p := newSignInProject(t, false)
	for _, actor := range []string{"ann", bobActor, "cy"} {
		p.must("keep", "--connection", calendarName, "--actor", actor, "--token-env", refreshEnv)
	}
	counts, _ := json.Marshal(p.must("counts"))
	if string(counts) != `{"counts":[{"connection":"calendar","people":3}]}` {
		t.Fatalf("AC-58 the counts hold names and numbers only, got %s", counts)
	}
	page := p.must("list", "--connection", calendarName, "--limit", "2")
	if page["next"] != bobActor || len(page["people"].([]any)) != 2 {
		t.Fatalf("AC-68 the list is paged, got %v", page)
	}
	if last := p.must("list", "--connection", calendarName, "--after", bobActor); len(last["people"].([]any)) != 1 {
		t.Fatalf("the next page holds the rest, got %v", last)
	}
	states := p.must("states")
	text, _ := json.Marshal(states)
	if calendar := stateIn(states, calendarName); calendar["people"] != float64(3) || len(calendar) != 3 ||
		strings.Contains(string(text), "ann") {
		t.Fatalf("AC-68 doctor shows a count, never names, got %s", text)
	}
	withdrawEach(t, p)
}

func withdrawEach(t *testing.T, p *signInProject) {
	t.Helper()
	gone := p.must("withdraw", "--connection", calendarName, "--actor", bobActor)
	if gone["withdrawn"] != true || gone["actor"] != bobActor {
		t.Fatalf("AC-40 the confirmation names the person by actor id, got %v", gone)
	}
	if again := p.must("withdraw", "--connection", calendarName, "--actor", bobActor); again["withdrawn"] != false {
		t.Fatalf("a second withdrawal finds nothing, got %v", again)
	}
	if all := p.must("withdraw", "--connection", calendarName); all["withdrawn"] != float64(2) {
		t.Fatalf("withdrawing a connection withdraws everyone on it, got %v", all)
	}
}

func TestSignInVerbsRefuseWhatTheyCannotDo(t *testing.T) {
	p := newSignInProject(t, false)
	if _, err := p.run("nonsense"); err == nil || !strings.Contains(err.Error(), "is not a verb") {
		t.Fatalf("got %v", err)
	}
	if _, err := p.run("states", "--bad"); err == nil {
		t.Fatal("an unknown flag is refused")
	}
	var out bytes.Buffer
	if err := runStore(context.Background(), []string{"sign-in"}, &out, os.Getenv); err == nil {
		t.Fatal("a verb is needed")
	}
	refusesABrokenStore(t, p)
}

func refusesABrokenStore(t *testing.T, p *signInProject) {
	t.Helper()
	link := p.must("link", "--connection", calendarName, "--actor", "ann")
	if !strings.HasPrefix(link["address"].(string), "https://guard.example/sign-in/start?link=") {
		t.Fatalf("got %v", link)
	}
	broken := filepath.Join(t.TempDir(), "store.json")
	_ = os.WriteFile(broken, []byte("{"), 0o600)
	if _, err := p.run("counts", "--store-config", broken); err == nil {
		t.Fatal("a store that cannot open is refused")
	}
	delete(p.env, memoryrules.KeyEnv)
	if _, err := p.run("link", "--connection", driveName); err == nil {
		t.Fatal("a link needs the guard key")
	}
	if line, err := p.run("counts"); err != nil || line["counts"] == nil {
		t.Fatalf("counts need no key, got %v %v", line, err)
	}
	p.args[5] = filepath.Join(t.TempDir(), "missing.json")
	if _, err := p.run("counts"); err == nil {
		t.Fatal("missing connections are refused")
	}
}

func stateIn(line map[string]any, connection string) map[string]any {
	for _, each := range line["connections"].([]any) {
		if state := each.(map[string]any); state["connection"] == connection {
			return state
		}
	}
	return nil
}

func TestAC6TheOwnerNamesAPersonAsTheirKeyCarriesThemAndALinkForNoOneIsRefused(t *testing.T) {
	p := newSignInProject(t, false)
	p.must("keep", "--connection", calendarName, "--actor", annActor, "--token-env", refreshEnv)
	people := p.must("list", "--connection", calendarName)["people"].([]any)
	if len(people) != 1 || people[0].(map[string]any)["actor"] != annActor {
		t.Fatalf("the list must name the person as the owner named them, got %v", people)
	}
	if state := p.must("state", "--connection", calendarName, "--actor", annActor); state["state"] == signin.StateNeeds {
		t.Fatalf("the person kept by name must be the one their key's runs find, got %v", state)
	}
	keptUnderTheKeysKind(t, p)
	if _, err := p.run("link", "--connection", calendarName); err == nil || !strings.Contains(err.Error(),
		"this run has no person") {
		t.Fatalf("a link for no one must be refused, got %v", err)
	}
	if drive := p.must("link", "--connection", driveName); drive["address"] == "" {
		t.Fatal("an installation sign-in needs no person")
	}
}

// keptUnderTheKeysKind reads the row the CLI kept: it is under the kind and name a run with the person's key carries,
// never the bare name, and a refused refresh shows in the owner's list.
func keptUnderTheKeysKind(t *testing.T, p *signInProject) {
	t.Helper()
	opened, err := embedded.Open(context.Background(), p.args[1])
	if err != nil {
		t.Fatal(err)
	}
	subject := events.Actor{Kind: events.ActorKey, Name: annActor}.Subject()
	_, bare := opened.ReadSignIn(calendarName, memoryrules.DefaultTenant, annActor)
	read, err := opened.ReadSignIn(calendarName, memoryrules.DefaultTenant, subject)
	if err != nil || bare == nil {
		t.Fatalf("want the row under %q only, got %v and %v", subject, err, bare)
	}
	_ = opened.MarkNeedsSignIn(calendarName, memoryrules.DefaultTenant, subject, read.Sealed)
	_ = opened.Close()
	people := p.must("list", "--connection", calendarName)["people"].([]any)
	if people[0].(map[string]any)["state"] != signin.StateNeeds {
		t.Fatalf("a refused refresh must show in the list, got %v", people)
	}
}
