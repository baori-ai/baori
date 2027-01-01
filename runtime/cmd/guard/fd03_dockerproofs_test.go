//go:build dockerproofs

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	onFakes       = "fakes"
	onLive        = "live"
	fixtureFolder = "../../../docker/runtime/approval-fixtures"
	tomasKey      = "fd03-key-of-tomas"
	taskFolder    = "/var/task"
	approvalsPath = "/api/approvals"
)

// askInside calls the guard from inside its container, over the loopback: the guard takes an approval answer with a
// typed name on its own machine only.
const askInside = `const {KEY,METHOD,ROUTE,BODY}=process.env
const said=await fetch("http://127.0.0.1:4317"+ROUTE,{method:METHOD,body:BODY||undefined,
  headers:{authorization:"Bearer "+KEY,"content-type":"application/json"}})
console.log(JSON.stringify({status:said.status,body:await said.text()}))`

// refundDesk is the runtime image serving the approval fixture.
type refundDesk struct {
	t         *testing.T
	container string
}

// openDesk starts the real runtime image in a mode with the fixture's plan, route and worker, an approvers file the
// fixture's script writes, and one operator key named tomas, who starts the runs.
func openDesk(t *testing.T, mode string) refundDesk {
	t.Helper()
	image := os.Getenv(runtimeImageEnv)
	if image == "" {
		t.Fatalf("the dockerproofs build needs %s set to the built runtime image", runtimeImageEnv)
	}
	fixtures, err := filepath.Abs(fixtureFolder)
	if err != nil {
		t.Fatal(err)
	}
	approvers, held := filepath.Join(t.TempDir(), "approvers.json"), filepath.Join(t.TempDir(), "keys.json")
	//nolint:gosec // the fixture's own script
	render := exec.CommandContext(t.Context(), "node", filepath.Join(fixtures, "render.mjs"), approvers,
		"maya=01KFD03MAYA0000000000000001", "sara=01KFD03SARA0000000000000002", "tomas=01KFD03TOMAS000000000000003")
	if said, err := render.CombinedOutput(); err != nil {
		t.Fatalf("writing the approvers file: %v: %s", err, said)
	}
	named := fmt.Sprintf(`{"keys":[{"name":"tomas","hash":%q,"permissions":["operator"]}]}`, keys.Hash(tomasKey))
	if err := os.WriteFile(held, []byte(named), 0o644); err != nil { //nolint:gosec // the container's own user reads it
		t.Fatal(err)
	}
	run := exec.CommandContext(t.Context(), "docker", "run", "--rm", "-d", //nolint:gosec // the built image
		"--entrypoint", taskFolder+"/bootstrap", "--read-only", "--tmpfs", "/tmp", "-e", "BAORI_GUARD_MODE="+mode,
		"-v", filepath.Join(fixtures, "worker.mjs")+":"+taskFolder+"/worker.mjs:ro",
		"-v", filepath.Join(fixtures, "plans")+":"+taskFolder+"/plans:ro",
		"-v", filepath.Join(fixtures, "entries.json")+":"+taskFolder+"/entries.json:ro",
		"-v", approvers+":/fixture/approvers.json:ro", "-v", held+":/fixture/keys.json:ro",
		image, "serve", "--approvers", "/fixture/approvers.json", "--keys", "/fixture/keys.json")
	id, err := run.Output()
	if err != nil {
		t.Fatalf("starting the runtime image: %v", err)
	}
	desk := refundDesk{t: t, container: strings.TrimSpace(string(id))}
	//nolint:gosec,noctx // the container this test started, removed when its context has ended
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", desk.container).Run() })
	if logs := bootedBy(t, desk.container, time.Now().Add(30*time.Second)); !strings.Contains(logs, "worker up=true") {
		t.Fatalf("the fixture worker did not start; logs:\n%s", logs)
	}
	return desk
}

func (d refundDesk) ask(method, route, body string) (int, string) {
	d.t.Helper()
	//nolint:gosec // the container this test started
	call := exec.CommandContext(d.t.Context(), "docker", "exec", "-e", "KEY="+tomasKey, "-e", "METHOD="+method,
		"-e", "ROUTE="+route, "-e", "BODY="+body, d.container, taskFolder+"/node", "--input-type=module", "-e", askInside)
	out, err := call.Output()
	var said struct {
		Status int    `json:"status"`
		Body   string `json:"body"`
	}
	if err != nil || json.Unmarshal(out, &said) != nil {
		d.t.Fatalf("%s %s from inside the container: %v: %s", method, route, err, out)
	}
	return said.Status, said.Body
}

// read asks for a route and reads its answer into a value.
func (d refundDesk) read(route string, into any) {
	d.t.Helper()
	status, body := d.ask(http.MethodGet, route, "")
	if status != http.StatusOK || json.Unmarshal([]byte(body), into) != nil {
		d.t.Fatalf("GET %s answered %d: %s", route, status, body)
	}
}

// refund starts a refund as tomas and gives its run id.
func (d refundDesk) refund(amount int) string {
	d.t.Helper()
	status, body := d.ask(http.MethodPost, "/api/runs",
		fmt.Sprintf(`{"agent":"refund","input":{"orderId":"A1","amount":%d}}`, amount))
	var started struct {
		RunID string `json:"runId"`
	}
	if status != http.StatusAccepted || json.Unmarshal([]byte(body), &started) != nil {
		d.t.Fatalf("the refund did not start: %d %s", status, body)
	}
	return started.RunID
}

// within asks until a question is answered, for at most ten seconds.
func (d refundDesk) within(what string, answered func() bool) {
	d.t.Helper()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for deadline := time.Now().Add(10 * time.Second); !answered(); <-tick.C {
		if time.Now().After(deadline) {
			d.t.Fatalf("%s never came; logs:\n%s", what, containerLogs(d.t, d.container))
		}
	}
}

// pending waits for the open approval at a path and gives the route its answers go to.
func (d refundDesk) pending(path string) string {
	d.t.Helper()
	route := ""
	d.within("the approval at "+path, func() bool {
		var listed struct {
			Approvals []store.Approval `json:"approvals"`
		}
		d.read(approvalsPath, &listed)
		for _, approval := range listed.Approvals {
			if approval.Path == path {
				route = approvalsPath + "/" + approval.ID
			}
		}
		return route != ""
	})
	return route
}

// answers posts an approval by a person and checks the status it gets.
func (d refundDesk) answers(route, by, change string, want int) string {
	d.t.Helper()
	status, body := d.ask(http.MethodPost, route, `{"decision":"approved","revision":1,"by":"`+by+`"`+change+`}`)
	if status != want {
		d.t.Fatalf("%s answering got %d %s, want %d", by, status, body, want)
	}
	return body
}

// run gives a run's status and the amount its refund step executed, nil when it executed none.
func (d refundDesk) run(id string) (string, any) {
	d.t.Helper()
	var shown struct {
		Run   store.Run          `json:"run"`
		Steps []store.StepResult `json:"steps"`
	}
	d.read("/api/runs/"+id, &shown)
	for _, step := range shown.Steps {
		if output, _ := step.Output.(map[string]any); step.Path == refundAgent {
			return shown.Run.Status, output["amount"]
		}
	}
	return shown.Run.Status, nil
}

func (d refundDesk) expectExecuted(id string, amount float64) {
	d.t.Helper()
	d.within(fmt.Sprintf("the refund of %v", amount), func() bool {
		status, executed := d.run(id)
		return status == store.RunCompleted && executed == amount
	})
}

func (d refundDesk) expectParked(id string) {
	d.t.Helper()
	if status, executed := d.run(id); status != store.RunWaiting || executed != nil {
		d.t.Fatalf("the run is %s and executed %v, want it waiting with nothing executed", status, executed)
	}
}

// @obligation AC-70
func TestAC70OnTheRealImageARefundApprovedForLessExecutesTheApprovedAmount(t *testing.T) {
	desk := openDesk(t, onFakes)
	id := desk.refund(140)
	large := desk.pending("largeRefund")
	desk.expectParked(id)
	if said := desk.answers(large, "tomas", "", http.StatusForbidden); !strings.Contains(said, "own starter") {
		t.Errorf("the starter was refused with %s", said)
	}
	desk.expectParked(id)
	desk.answers(large, "sara", `,"change":{"amount":120}`, http.StatusOK)
	desk.expectExecuted(id, 120)
}

// @obligation AC-70
func TestAC70OnTheRealImageALargeRefundRunsOnlyAfterASecondDifferentPerson(t *testing.T) {
	desk := openDesk(t, onFakes)
	id := desk.refund(1200)
	desk.answers(desk.pending("largeRefund"), "sara", "", http.StatusOK)
	both := desk.pending("fourEyes")
	desk.expectParked(id)
	desk.answers(both, "sara", "", http.StatusOK)
	desk.expectParked(id)
	if said := desk.answers(both, "sara", "", http.StatusConflict); !strings.Contains(said, "already answered") {
		t.Errorf("the same person was refused with %s", said)
	}
	desk.answers(both, "tomas", "", http.StatusForbidden)
	desk.expectParked(id)
	desk.answers(both, "maya", "", http.StatusOK)
	desk.expectExecuted(id, 1200)
}

// @obligation AC-70
// TestAC70TheStepUpGateIsOffWithNoSignInAndALiveGuardThenTakesNoTypedName asserts the step-up gate's state: with no
// console sign-in the image serves no step-up in either mode, so on fakes a typed name answers a high-risk approval,
// and live nobody can until a person signs in.
func TestAC70TheStepUpGateIsOffWithNoSignInAndALiveGuardThenTakesNoTypedName(t *testing.T) {
	const stepUpRoute = "/console/step-up"
	fakes, live := openDesk(t, onFakes), openDesk(t, onLive)
	for name, desk := range map[string]refundDesk{onFakes: fakes, onLive: live} {
		if status, body := desk.ask(http.MethodGet, stepUpRoute, ""); status != http.StatusNotFound {
			t.Errorf("on %s the step-up page answered %d %s, want none served", name, status, body)
		}
	}
	taken := fakes.refund(140)
	fakes.answers(fakes.pending("largeRefund"), "sara", "", http.StatusOK)
	fakes.expectExecuted(taken, 140)
	id := live.refund(140)
	said := live.answers(live.pending("largeRefund"), "sara", "", http.StatusForbidden)
	if !strings.Contains(said, "sign in again") {
		t.Errorf("a live answer with no sign-in was refused with %s", said)
	}
	live.expectParked(id)
}
