package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/internal/memorykeys"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	memoryrules "github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/store/postgres"
)

const postgresConnections = `{"format":1,"connections":{"db":{"driver":"postgres","settings":{},` +
	`"env":[{"setting":"url","key":"DB_URL","fallback":false}]}}}`

func TestAStoreFolderInAProjectWithNoGitignoreIsRefused(t *testing.T) {
	inProject(t, "")
	writeFile(t, "package.json", `{}`)
	s := servingOn(embedded.DefaultPath)
	if _, err := startStore(context.Background(), &s); err == nil || !strings.Contains(err.Error(), "not in .gitignore") {
		t.Fatalf("a project with no .gitignore gave %v", err)
	}
}

func TestAStoreConfigThatCannotBeReadStopsTheGuardAndGuardStore(t *testing.T) {
	inProject(t, "storage/\n")
	if err := os.MkdirAll(".baori/store.json", 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	s := servingOn(embedded.DefaultPath)
	if _, err := startStore(context.Background(), &s); err == nil || !strings.Contains(err.Error(), "reading") {
		t.Fatalf("an unreadable config gave %v", err)
	}
	if err := runStore(context.Background(), nil, &bytes.Buffer{}, nil); err == nil {
		t.Fatal("guard store read an unreadable config")
	}
}

func TestAPostgresStoreThatCannotBeReachedStopsTheGuardNamingTheConnection(t *testing.T) {
	inProject(t, "storage/\n")
	writeFile(t, ".baori/store.json", `{"store":1,"connection":"db"}`)
	writeFile(t, ".baori/connections.json", postgresConnections)
	s := servingOn(embedded.DefaultPath)
	s.env = func(key string) string {
		if strings.HasPrefix(key, "BAORI_STORE_") {
			return ""
		}
		return "postgres://nobody@127.0.0.1:1/db?sslmode=disable&connect_timeout=1"
	}
	if _, err := startStore(context.Background(), &s); err == nil || !strings.Contains(err.Error(), "did not answer") {
		t.Fatalf("an unreachable postgres gave %v", err)
	}
}

func TestAC4AnInvalidPoolSettingStopsTheGuardNamingTheSetting(t *testing.T) {
	inProject(t, "storage/\n")
	writeFile(t, ".baori/store.json", `{"store":1,"connection":"db"}`)
	writeFile(t, ".baori/connections.json", postgresConnections)
	s := servingOn(embedded.DefaultPath)
	s.env = func(key string) string {
		if key == postgres.MaxOpenConnsSetting {
			return "lots"
		}
		return "postgres://nobody@127.0.0.1:1/db?sslmode=disable&connect_timeout=1"
	}
	_, err := startStore(context.Background(), &s)
	if err == nil || !strings.Contains(err.Error(), postgres.MaxOpenConnsSetting) {
		t.Fatalf("an invalid pool setting gave %v", err)
	}
}

// postgresEnv gives the store connection's url and a memory key, or nothing for the key when none is given.
func postgresEnv(address, key string) func(string) string {
	return func(name string) string {
		switch name {
		case memoryrules.KeyEnv:
			return key
		case "DB_URL":
			return address
		}
		return ""
	}
}

func TestAC8ALivePostgresStoreWithNoMemoryKeyIsRefusedBeforeItIsReached(t *testing.T) {
	inProject(t, "storage/\n")
	writeFile(t, ".baori/store.json", `{"store":1,"connection":"db"}`)
	writeFile(t, ".baori/connections.json", postgresConnections)
	s := servingOn(embedded.DefaultPath)
	s.options.Mode = engine.ModeLive
	s.env = postgresEnv("postgres://nobody:canary-password@127.0.0.1:1/db?sslmode=disable", "")
	_, err := startStore(context.Background(), &s)
	if err == nil || !strings.Contains(err.Error(), memoryrules.KeyEnv) || strings.Contains(err.Error(), "canary") {
		t.Fatalf("a postgres store with no memory key gave %v", err)
	}
	if _, statErr := os.Stat(filepath.Join("storage", memorykeys.InputKeyFile)); statErr == nil {
		t.Fatal("a host key file was made for a postgres store")
	}
}

func TestAPostgresStoreOpensWhenTheServerIsNamed(t *testing.T) {
	address := conformance.PostgresURL(t)
	inProject(t, "storage/\n")
	writeFile(t, ".baori/store.json", `{"store":1,"connection":"db"}`)
	writeFile(t, ".baori/connections.json", postgresConnections)
	s := servingOn(embedded.DefaultPath)
	s.env = postgresEnv(address, hex.EncodeToString(bytes.Repeat([]byte{7}, 32)))
	opened, err := startStore(context.Background(), &s)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer func() { _ = opened.Close() }()
	if opened.kind != "postgres" || opened.name != "db" || opened.records == nil {
		t.Fatalf("opened %+v", opened)
	}
}

// failing is a store whose reads or writes of runs and events fail, as a broken disk would.
type failing struct {
	*memory.Store
	runs, update, append bool
}

var errBroken = errors.New("the disk is gone")

func (f failing) Runs(status string) ([]store.Run, error) {
	if f.runs {
		return nil, errBroken
	}
	return f.Store.Runs(status)
}

func (f failing) LapsedRuns(status string, now time.Time, after int64, limit int) ([]string, int64, error) {
	if f.runs {
		return nil, 0, errBroken
	}
	return f.Store.LapsedRuns(status, now, after, limit)
}

func (f failing) UpdateRun(run store.Run) error {
	if f.update {
		return errBroken
	}
	return f.Store.UpdateRun(run)
}

func (f failing) AppendEvent(runID string, e events.Event) (int, error) {
	if f.append {
		return 0, errBroken
	}
	return f.Store.AppendEvent(runID, e)
}

func TestAC119ARunsListThatCannotBeReadOrATicketKeyThatCannotStopsTheStart(t *testing.T) {
	g := newWakeGuard(t, map[string]string{"looker": lookPlan}, routesOf())
	s := g.serving()
	opened, e, api, err := start(context.Background(), &s)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer func() { _ = opened.Close() }()
	defer e.Close()
	unreadable := failing{Store: memory.New(), runs: true}
	broken := engine.New(engine.Options{Store: unreadable, Logger: slog.New(slog.DiscardHandler)})
	defer broken.Close()
	if err := startSlowTools(serving{logger: s.logger, clock: s.clock}, broken, api); !errors.Is(err, errBroken) {
		t.Fatalf("a runs list that cannot be read gave %v", err)
	}
	writeFile(t, filepath.Join(filepath.Dir(embedded.DefaultPath), memorykeys.InputKeyFile), "not hex")
	if err := startSlowTools(s, e, api); err == nil || !strings.Contains(err.Error(), "the ticket key") {
		t.Fatalf("a ticket key that cannot be read gave %v", err)
	}
}

func TestAStoreFileThatCannotBeOpenedStopsTheGuard(t *testing.T) {
	t.Chdir(t.TempDir())
	writeFile(t, "blocked", "")
	s := servingOn("blocked/storage/baori.db")
	s.logger = nil
	if _, err := startStore(context.Background(), &s); err == nil || !strings.Contains(err.Error(), "guard serve:") {
		t.Fatalf("a store under a file gave %v", err)
	}
	if _, _, _, err := start(context.Background(), &serving{}); !errors.Is(err, errNoStore) {
		t.Fatalf("starting with no store gave %v", err)
	}
}

func TestALiveGuardWithAMemoryKeyTooShortIsNotWired(t *testing.T) {
	opts := options(t)
	opts.Mode = "live"
	live := serving{options: opts, env: envWith("short"), logger: slog.New(slog.DiscardHandler)}
	if _, _, err := wire(context.Background(), live); err == nil {
		t.Fatal("a live guard with a short memory key was wired")
	}
	if samplesOf("") != nil || samplesOf(t.TempDir()) == nil {
		t.Fatal("the samples folder was not read as given")
	}
}

const toolsConnections = `{"format":1,"connections":{"desk":{"driver":"openapi","settings":{},"env":[],` +
	`"hosts":["api.desk.example"],"server":"https://api.desk.example"}}}`

func deskTool(digit, request string) string {
	return `{"connection":"desk","source":"openapi","access":"read","description":"Reads.",` +
		`"input":{"type":"object"},"output":{"type":"object"},"hash":"sha256:` + strings.Repeat(digit, 64) +
		`","method":"GET","path":"/t","request":` + request + `}`
}

func TestAC39GuardToolsPrintsWhetherEachToolIsCalledLive(t *testing.T) {
	dir := t.TempDir()
	conns, tools := filepath.Join(dir, "connections.json"), filepath.Join(dir, "tools.json")
	refused := `{"refused":"its parameter X-Trace is a header, which the guard does not send live"}`
	body := `{"format":1,"tools":{"desk/read":` + deskTool("0", `{"body":"none"}`) +
		`,"desk/traced":` + deskTool("1", refused) + `}}`
	if err := os.WriteFile(conns, []byte(toolsConnections), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tools, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runTools([]string{connectionsFlag, conns, "--tools", tools}, &out); err != nil {
		t.Fatal(err)
	}
	want := `{"tools":[{"tool":"desk/read","live":true,"hosts":["api.desk.example"]},{"tool":"desk/traced",` +
		`"live":false,"refused":"the guard cannot call this tool live: tool desk/traced of connection desk: ` +
		`its parameter X-Trace is a header, which the guard does not send live"}]}`
	if strings.TrimSpace(out.String()) != want {
		t.Errorf("guard tools printed %s", out.String())
	}
	for _, args := range [][]string{{"-x"}, {connectionsFlag, tools}, {connectionsFlag, conns, "--tools", conns}} {
		if err := runTools(args, &bytes.Buffer{}); err == nil || !strings.HasPrefix(err.Error(), "guard tools:") {
			t.Errorf("%v must be refused with a sentence, got %v", args, err)
		}
	}
}

func TestAC38ALiveGuardListsTheToolsItCallsAndTheirHosts(t *testing.T) {
	dir := t.TempDir()
	conns, tools := filepath.Join(dir, "connections.json"), filepath.Join(dir, "tools.json")
	refused := `{"refused":"its parameter X-Trace is a header, which the guard does not send live"}`
	body := `{"format":1,"tools":{"desk/read":` + deskTool("0", `{"body":"none"}`) +
		`,"desk/traced":` + deskTool("1", refused) + `}}`
	if os.WriteFile(conns, []byte(toolsConnections), 0o600) != nil || os.WriteFile(tools, []byte(body), 0o600) != nil {
		t.Fatal("writing the compiled files")
	}
	table, err := connections.Load(conns)
	if err != nil {
		t.Fatal(err)
	}
	held, err := connections.LoadTools(tools)
	if err != nil {
		t.Fatal(err)
	}
	live := serving{options: serveOptions{Mode: engine.ModeLive}}
	got := reachOf(live, table, held)
	if len(got) != 1 || got[0].Tool != "desk/read" || !slices.Equal(got[0].Hosts, []string{"api.desk.example"}) {
		t.Errorf("a live guard reaches %+v, want desk/read on api.desk.example only", got)
	}
	if reachOf(serving{options: serveOptions{Mode: engine.ModeFakes}}, table, held) != nil {
		t.Error("a guard on fakes must reach nothing")
	}
	if reachOf(live, table, nil) != nil {
		t.Error("a live guard with no tools must reach nothing")
	}
}

const connectionsFlag = "--connections"
