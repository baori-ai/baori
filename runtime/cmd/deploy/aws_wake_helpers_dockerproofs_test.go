//go:build dockerproofs

package main

import (
	"database/sql"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	awsfrontdesk "github.com/baori-ai/baori/runtime/internal/drivers/aws/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/store/frontdesk"
	"github.com/baori-ai/baori/runtime/internal/wakes/eventbridge"
)

// docker runs the docker CLI with the AC-11 proof's arguments and gives its trimmed output.
func docker(t *testing.T, args ...string) string {
	t.Helper()
	//nolint:gosec // docker, with the proof's own arguments
	out, err := exec.CommandContext(t.Context(), "docker", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("docker %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// until asks done every few seconds until it answers true, or gives false once limit has passed.
func until(t *testing.T, limit time.Duration, done func() bool) bool {
	t.Helper()
	for deadline := time.After(limit); !done(); {
		select {
		case <-deadline:
			return false
		case <-time.After(3 * time.Second):
		}
	}
	return true
}

// The loopback hop, test wiring only. The guard takes plain http only on a loopback host (eventbridge Settings.base
// refuses http://aws-router:8080, rightly), and floci's Lambda container reaches the compose router only by name. So
// the proof's agent image starts a node TCP forwarder on 127.0.0.1:4566 to the router before the image's own
// /lambda-entrypoint.sh, and the guard's endpoint is that loopback address. The runtime image, bootstrap, the guard,
// its store and its wakes run unchanged; real AWS reaches its https endpoints with no hop.
const (
	hopScript   = "proof-hop.mjs"
	hopEndpoint = "http://127.0.0.1:4566"
	hopLines    = "COPY " + hopScript + " /opt/proof/\nENTRYPOINT [ \"/bin/sh\", \"-c\", " +
		"\"/var/task/node /opt/proof/" + hopScript + " & exec /lambda-entrypoint.sh \\\"$0\\\"\" ]\n"
)

// hopSource is the forwarder's code, piping each connection on 127.0.0.1:4566 to the router's host and port.
func hopSource(t *testing.T, router string) string {
	t.Helper()
	parsed, err := url.Parse(router)
	if err != nil || parsed.Hostname() == "" || parsed.Port() == "" {
		t.Fatalf("AC-11 the router address %q has no host and port", router)
	}
	return "import net from 'node:net'\nnet.createServer((c) => { const u = net.connect(" + parsed.Port() + ", '" +
		parsed.Hostname() + "'); c.on('error', () => u.destroy()); u.on('error', () => c.destroy()); " +
		"c.pipe(u).pipe(c) }).listen(4566, '127.0.0.1')\n"
}

// held reads every wake claim key, from the environment's DynamoDB front desk the guard claims on (table
// <environment>-desk, items pk "wake-claim:<tenant>" and sk "wake", a NUL and <route>@<at>, frontdesk moved.key),
// and the number of runs in the proof's Data API database; none of either while the guard has claimed nothing.
func (p *wakeProof) held(t *testing.T, db *sql.DB) ([]string, string) {
	t.Helper()
	var claims []string
	var runs string
	var scanned struct {
		Items []map[string]map[string]string
	}
	in := map[string]string{"TableName": p.desk}
	if p.client(awsfrontdesk.Service).JSON(t.Context(), "1.0", "DynamoDB_20120810.Scan", in, &scanned) == nil {
		for _, item := range scanned.Items {
			claim, ok := strings.CutPrefix(item["sk"]["S"], frontdesk.WakeScope+"\x00")
			if ok && strings.HasPrefix(item["pk"]["S"], string(frontdesk.WakeClaim)+":") {
				claims = append(claims, claim)
			}
		}
	}
	_ = db.QueryRowContext(t.Context(), `SELECT count(*)::text FROM runs`).Scan(&runs)
	return claims, runs
}

// armed waits until the emulator holds the route's schedule in the environment's own group, and logs the group. The
// test has called nothing yet, so the call the deploy itself made is what started the guard that armed it.
func (p *wakeProof) armed(t *testing.T, environment, name string) {
	t.Helper()
	held := ""
	var refused error
	if !until(t, 2*time.Minute, func() bool {
		listed, err := p.client(eventbridge.Service).Do(t.Context(), call.Request{
			Method: http.MethodGet, Path: "/schedules", Query: url.Values{"ScheduleGroup": {environment}},
		})
		held, refused = string(listed.Body), err
		return err == nil && strings.Contains(held, `"`+name+`"`)
	}) {
		t.Fatalf("AC-11 the emulator holds no schedule %s with no call of the agent, so the guard armed none: %s %v",
			name, held, refused)
	}
	t.Logf("AC-11 armed with no call of the agent, the schedules of the group %s: %s", environment, held)
}
