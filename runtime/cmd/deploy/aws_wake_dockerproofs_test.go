//go:build dockerproofs

package main

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	awsdriver "github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/ecr"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambda"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambdart"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/eventbridge"
)

// The settings this proof reads, all exported by scripts/dockerproofs.mjs once docker/compose.aws.yaml is up. The
// Lambda endpoint is the compose router the function's guard reaches on the Lambda network: Data API calls go to
// local-data-api and every other AWS call to floci. It is test wiring only; the runtime holds no emulator host.
const (
	wakeAccount     = "000000000000"
	wakeRegion      = "us-east-1"
	wakeCadence     = 5 * time.Minute
	wakeAddress     = "every 5 minutes UTC"
	wakeSource      = "env:CUSTOMER_"
	wakeEnvironment = "production"
)

// schedulerEvent is the one pinned shape of a scheduler wake, copied from the AWS pages read on 2026-11-28:
// https://docs.aws.amazon.com/scheduler/latest/UserGuide/managing-schedule-context-attributes.html says EventBridge
// Scheduler replaces <aws.scheduler.scheduled-time> in the target's Input with "the time you specified for the
// schedule to invoke its target, for example, 2022-03-22T18:59:43Z", and
// https://docs.aws.amazon.com/scheduler/latest/UserGuide/managing-targets-templated.html says a Lambda Invoke
// templated target gets that Input. The Input is what the wakes driver writes, with the route name left as <route>.
const (
	schedulerEvent = `{"kind":"route","name":"<route>","at":"<aws.scheduler.scheduled-time>"}`
	scheduledTime  = "<aws.scheduler.scheduled-time>"
)

// eventOf is the event the scheduler delivers for the route wake at, from the pinned shape, which must be the one
// the wakes driver writes; the guard answering it as handled shows the guard reads it.
func eventOf(t *testing.T, name string, at time.Time) json.RawMessage {
	t.Helper()
	written := eventbridge.Input(wakes.Payload{Kind: wakes.KindRoute, Name: "<route>", At: scheduledTime})
	if written != schedulerEvent {
		t.Fatalf("AC-11 the wakes driver writes %s, not the pinned scheduler shape %s", written, schedulerEvent)
	}
	return json.RawMessage(strings.NewReplacer("<route>", name, scheduledTime, at.UTC().Format(time.RFC3339)).
		Replace(schedulerEvent))
}

type wakeProof struct {
	b                                                   *bench
	env                                                 map[string]string
	emulator, registry, database, suffix, company, desk string
}

func needWakeProof(t *testing.T) *wakeProof {
	t.Helper()
	env := map[string]string{
		"BAORI_TEST_AWS_EMULATOR":        os.Getenv("BAORI_TEST_AWS_EMULATOR"),
		"BAORI_TEST_IMAGE_REGISTRY":      os.Getenv("BAORI_TEST_IMAGE_REGISTRY"),
		"BAORI_TEST_AWS_LAMBDA_ENDPOINT": os.Getenv("BAORI_TEST_AWS_LAMBDA_ENDPOINT"),
		"BAORI_STORE_POSTGRES_URL":       os.Getenv("BAORI_STORE_POSTGRES_URL"),
	}
	for key, value := range env {
		if value == "" {
			t.Fatal("AC-11 needs " + key + " set; run it through scripts/dockerproofs.mjs")
		}
	}
	suffix := strings.TrimPrefix(drivertest.Digest(time.Now().Nanosecond()), "sha256:")[:6]
	p := &wakeProof{b: newBench(t), env: env, emulator: env["BAORI_TEST_AWS_EMULATOR"], suffix: suffix}
	p.registry, p.database, p.company = env["BAORI_TEST_IMAGE_REGISTRY"], "aw_"+suffix, "acme"+suffix
	admin := p.db(t, "baori")
	if _, err := admin.ExecContext(t.Context(), `CREATE DATABASE `+p.database); err != nil {
		t.Fatalf("AC-11 creating the proof's database: %v", err)
	}
	t.Cleanup(func() { _, _ = admin.ExecContext(context.Background(), `DROP DATABASE `+p.database+` WITH (FORCE)`) })
	for key, value := range map[string]string{
		aws.EndpointKey: p.emulator, "AWS_REGION": wakeRegion, "CUSTOMER_AWS_ACCESS_KEY_ID": "customer-key",
		"CUSTOMER_AWS_SECRET_ACCESS_KEY": "customer-secret", awsdriver.KeyBaseImage: p.registry + "/acme/agent" + p.suffix,
		SocketKey: cmp.Or(os.Getenv("BAORI_TEST_DOCKER_SOCKET"), DefaultSocket),
	} {
		p.b.env[key] = value
	}
	return p
}

// db opens a database on the compose Postgres the Data API fronts, closed when the proof ends.
func (p *wakeProof) db(t *testing.T, database string) *sql.DB {
	t.Helper()
	db, err := sql.Open("pgx", strings.Replace(p.env["BAORI_STORE_POSTGRES_URL"], "/baori?", "/"+database+"?", 1))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func (p *wakeProof) client(service string) *call.Client {
	return &call.Client{
		Settings: aws.Settings{Region: wakeRegion, Endpoint: p.emulator}, Host: service, Service: service,
		Credentials: func(string) string { return "test" },
	}
}

// pinRuntime pushes the local runtime image to the compose registry and pins its digest, release-signed, as the
// runtime and in the connector's place, so deploy installs both from the pin as it always does. docker trims its
// output, so the first RepoDigest gets its leading space back before the pushed repository's digest is cut out.
func (p *wakeProof) pinRuntime(t *testing.T) (string, string) {
	t.Helper()
	local, runtime := cmp.Or(os.Getenv("BAORI_TEST_LAMBDA_IMAGE"), "baori-runtime"), p.registry+"/baori/runtime"+p.suffix
	docker(t, "tag", local, runtime+":proof")
	docker(t, "push", "-q", runtime+":proof")
	held := " " + docker(t, "image", "inspect", "--format", "{{range .RepoDigests}} {{.}}{{end}}", local) + " "
	_, digest, _ := strings.Cut(held, " "+runtime+"@")
	if digest, _, _ = strings.Cut(digest, " "); !strings.HasPrefix(digest, "sha256:") {
		t.Fatalf("AC-11 the pushed runtime %s has no digest in %q", runtime, held)
	}
	pinned := p.b.pinImage(t, p.b.trusted, p.b.trusted.Image(t, runtime, digest))
	p.b.pin(t, Pin{Runtime: pinned, Connector: pinned})
	return runtime, digest
}

// buildAgent writes the compiled project (one agent whose approval step holds its run, a schedule route every five
// minutes and the Data API store on the proof's own database) and builds the agent image FROM the pinned runtime
// digest, as baori build --image writes its Dockerfile. The ENV and hop lines are test wiring: the guard's one AWS
// endpoint is a loopback hop to the compose router (see hopSource), with synthetic local keys. The files are
// world-readable, as a customer's build context is, since COPY keeps their mode and the guard runs as USER 2000.
func (p *wakeProof) buildAgent(t *testing.T, from string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range map[string]string{
		"plans/nudged.json": `{"plan":1,"agent":"nudged","version":"1.0.0","steps":[{"id":"ask","kind":"approval",` +
			`"approvers":["lead"],"via":{"email":true},"within":"3h"}]}`,
		"entries.json": `{"entries":1,"routes":[{"kind":"schedule","address":"` + wakeAddress + `","agent":"nudged",` +
			`"file":"entries/agents.ts","auth":{"kind":"api-key"},"public":false,` +
			`"schedule":{"cadence":"everyMinutes","every":5,"zone":"UTC"}}]}`,
		"tools.json": `{"format":1,"tools":{}}`, "store.json": `{"store":1,"connection":"runs"}`,
		"connections.json": `{"format":1,"connections":{"runs":{"driver":"dataapi","settings":{"region":"us-east-1",` +
			`"resourceArn":"arn:aws:rds:us-east-1:000000000000:cluster:baori","secretArn":"arn:aws:secretsmanager:` +
			`us-east-1:000000000000:secret:baori","database":"` + p.database + `"},"env":[]}}}`,
		"Dockerfile": "FROM " + from + "\nCOPY plans /var/task/plans\nCOPY *.json /var/task/\n" + hopLines + "ENV " +
			aws.EndpointKey + "=" + hopEndpoint + " AWS_REGION=us-east-1 AWS_ACCESS_KEY_ID=local " +
			"AWS_SECRET_ACCESS_KEY=local\nUSER 2000:2000\nCMD [ \"bootstrap\" ]\n",
		hopScript: hopSource(t, p.env["BAORI_TEST_AWS_LAMBDA_ENDPOINT"]),
	} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		//nolint:gosec // the image's build context, read by the image's non-root user
		if os.MkdirAll(filepath.Dir(path), 0o755) != nil || os.WriteFile(path, []byte(text), 0o644) != nil {
			t.Fatalf("writing %s", name)
		}
	}
	kept := storeFiles
	storeFiles.store, storeFiles.connections = filepath.Join(dir, "store.json"), filepath.Join(dir, "connections.json")
	t.Cleanup(func() { storeFiles = kept })
	docker(t, "build", "-q", "-t", "acme/agent-proof:"+p.suffix, dir)
	return "acme/agent-proof:" + p.suffix
}

// registryLogin logs who answered the registry token: floci, or the test-only stand-in in front of floci when floci
// does not answer GetAuthorizationToken. The stand-in lives in this test file alone.
func (p *wakeProof) registryLogin(t *testing.T) {
	t.Helper()
	if _, err := (ecr.Client{Call: p.client(ecr.Service)}).Token(t.Context()); err == nil {
		t.Log("AC-11 registry token: floci answered GetAuthorizationToken")
		return
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.Header.Get("X-Amz-Target"), ".GetAuthorizationToken") {
			target, _ := url.Parse(p.emulator)
			httputil.NewSingleHostReverseProxy(target).ServeHTTP(w, r)
			return
		}
		token := base64.StdEncoding.EncodeToString([]byte("AWS:synthetic-registry-password"))
		_, _ = w.Write([]byte(`{"authorizationData":[{"authorizationToken":"` + token + `","expiresAt":4102444800,` +
			`"proxyEndpoint":"http://` + p.registry + `"}]}`))
	}))
	t.Cleanup(server.Close)
	p.b.env[aws.EndpointKey] = server.URL
	t.Log("AC-11 registry token: emulated, floci did not answer GetAuthorizationToken, so a test-only stand-in did")
}

// deploy runs the deploy steps of --target aws the CLI runs after --print-pin: push the agent image FROM the pin,
// then deploy the pushed digest the customer signed with the runtime digest bound, which the function then holds.
func (p *wakeProof) deploy(t *testing.T, digest, local string) drivers.EnvironmentRef {
	t.Helper()
	args := []string{targetFlag, seamAWS, "--account", wakeAccount, "--region", wakeRegion, "--credentials=" + wakeSource}
	args = append(args, "--company", p.company)
	t.Cleanup(func() { p.remove(t, "") })
	result, code, out := p.b.run(t, append(args, "--push", local))
	repository, agent, _ := strings.Cut(result.Pushed, "@")
	if code != 0 || repository != p.b.env[awsdriver.KeyBaseImage] || agent == "" {
		t.Fatalf("AC-11 --push gave %d %+v\n%s", code, result, out)
	}
	var payload ImagePayload
	payload.Critical.Identity.Reference, payload.Critical.Image.Digest = repository, agent
	payload.Critical.Type, payload.Optional = imagesig.SimpleSigningType, map[string]string{RuntimeDigestKey: digest}
	body, _ := json.Marshal(payload)
	customer := drivertest.NewSigner(t)
	pushed := result.Pushed
	result, code, out = p.b.run(t, append(args, "--image", pushed, "--image-payload",
		p.b.file(t, "agent.json", body), "--image-signature", p.b.file(t, "agent.sig", customer.Sign(t, body)),
		"--image-key", p.b.file(t, "customer.pub", customer.PublicPEM(t))))
	if code != 0 || result.Digest != agent {
		t.Fatalf("AC-11 deploying the signed agent image gave %d %+v\n%s", code, result, out)
	}
	environment := p.environment(wakeEnvironment)
	function, found, err := lambda.Client{Call: p.client(lambda.Service)}.Get(t.Context(), environment.ID)
	if err != nil || !found || function.ImageURI != pushed {
		t.Fatalf("AC-11 the function holds %q (%v), not the agent image %s", function.ImageURI, err, pushed)
	}
	return environment
}

func (p *wakeProof) environment(name string) drivers.EnvironmentRef {
	ref := drivers.LocationRef{ID: wakeAccount + ":" + wakeRegion}
	environment := drivers.Environment{Name: name, Company: p.company}
	return drivers.EnvironmentRef{Location: ref, ID: awsdriver.EnvironmentID(ref, environment)}
}

// remove cancels the named schedule, or with none named removes both environments deploy attached, the runtime's
// and the connector's.
func (p *wakeProof) remove(t *testing.T, schedule string) {
	t.Helper()
	made, err := awsdriver.ForDeploy(func(key string) string { return p.b.env[key] }, p.b.trusted.Public(), wakeSource)
	if err == nil && schedule != "" {
		err = made.Unschedule(t.Context(), p.environment(wakeEnvironment), schedule)
	}
	if err == nil && schedule == "" {
		_, err = made.Remove(context.Background(), p.environment(wakeEnvironment))
		if waiting := new(*drivers.RunsWaitingError); errors.As(err, waiting) {
			t.Logf("AC-95 the removal was refused while a run waits, so the proof takes the pieces away itself: %v", err)
			_, err = made.RemoveConnector(context.Background(), p.environment(wakeEnvironment))
		}
	}
	if err == nil && schedule == "" {
		_, err = made.RemoveConnector(context.Background(), p.environment(wakeEnvironment+connectorSuffix))
	}
	if err != nil {
		t.Errorf("AC-11 removing the schedule %q or the proof's environments: %v", schedule, err)
	}
}

// boundary creates the baori-boundary policy the customer creates before the first deploy, one already there counted.
func (p *wakeProof) boundary(t *testing.T) {
	t.Helper()
	document, err := awsdriver.BoundaryPolicy(wakeAccount)
	iam := p.client(lambda.IAMService)
	form := url.Values{"Action": {"CreatePolicy"}, "Version": {"2010-05-08"}, "PolicyDocument": {document}}
	form.Set("PolicyName", awsdriver.BoundaryName)
	if err == nil {
		_, err = iam.Do(t.Context(), call.Request{
			Method: http.MethodPost, Path: "/", Body: []byte(form.Encode()),
			Header: http.Header{"Content-Type": {"application/x-www-form-urlencoded; charset=utf-8"}},
		})
	}
	if err != nil && !call.Is(err, "EntityAlreadyExists") {
		t.Fatalf("creating the %s policy on the emulator: %v", awsdriver.BoundaryName, err)
	}
}

// invoke delivers one event to the function's live alias, retrying while its copy starts, and gives the answer.
func (p *wakeProof) invoke(t *testing.T, function string, event json.RawMessage) (answer string) {
	t.Helper()
	var err error
	if !until(t, 3*time.Minute, func() bool {
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		got, failed := lambda.Client{Call: p.client(lambda.Service)}.Invoke(ctx, function, event)
		answer, err = string(got), failed
		return err == nil
	}) {
		t.Fatalf("AC-11 the function %s did not answer within three minutes: %v %s", function, err, answer)
	}
	return answer
}

// armed lists the schedules the emulator holds in the environment's own group and logs them, which must include the
// route's: the ping is answered only once the guard serves, and the guard serves only once its schedules are armed.
func (p *wakeProof) armed(t *testing.T, environment, name string) {
	t.Helper()
	listed, err := p.client(eventbridge.Service).Do(t.Context(), call.Request{
		Method: http.MethodGet, Path: "/schedules", Query: url.Values{"ScheduleGroup": {environment}},
	})
	t.Logf("AC-11 the schedules of the group %s: %s %v", environment, listed.Body, err)
	if err != nil || !strings.Contains(string(listed.Body), `"`+name+`"`) {
		t.Fatalf("AC-11 the emulator holds no schedule %s, so the guard armed none", name)
	}
}

// AC-11: an agent image FROM the local runtime digest, pushed to the compose registry and deployed through the AWS
// driver on floci with the Data API store, handles one scheduled wake delivered twice exactly once: one run record
// and one claim. The first delivery is floci's own firing of the schedule the guard armed, and the proof fails when
// none comes within two cadences. Only the second is emulated, with the pinned scheduler event, since floci delivers
// each firing once. On AWS the run record is in the Data API database and the claim on the environment's DynamoDB
// front desk, not in the store's repeats table (see held).
//
// @obligation AC-11 LW-04
func TestAC11AScheduledWakeOnTheAgentImageIsHandledOnceOnTheDataAPIStore(t *testing.T) {
	p := needWakeProof(t)
	p.boundary(t)
	p.registryLogin(t)
	runtime, digest := p.pinRuntime(t)
	environment := p.deploy(t, digest, p.buildAgent(t, runtime+"@"+digest))
	p.desk = environment.ID + "-desk"
	pinged := p.invoke(t, environment.ID, json.RawMessage(lambdart.PingEvent))
	t.Logf("AC-11 the ping answered %s", pinged)
	if !strings.Contains(pinged, `"guard":"started"`) {
		t.Fatalf("AC-11 the guard of the deployed image did not start: %s", pinged)
	}
	name := wakes.RouteName(entries.Route{Kind: entries.KindSchedule, Address: wakeAddress, Agent: "nudged"})
	p.armed(t, environment.ID, name)
	db := p.db(t, p.database)
	at := p.fired(t, db, name)
	if answer := p.invoke(t, environment.ID, eventOf(t, name, at)); !strings.Contains(answer, `"wake":"handled"`) {
		t.Fatalf("AC-11 the wake delivered a second time answered %s", answer)
	}
	if claims, runs := p.held(t, db); len(claims) != 1 || claims[0] != name+"@"+at.Format(time.RFC3339) || runs != "1" {
		t.Fatalf("AC-11 the Data API store holds the claims %v and %s runs, want one of each", claims, runs)
	}
}

// fired waits two cadences for floci to fire the route's schedule the guard armed and the guard to claim it and start
// one run, then cancels the schedule so no later firing adds a run. It gives the time that firing was for.
func (p *wakeProof) fired(t *testing.T, db *sql.DB, name string) time.Time {
	t.Helper()
	var at time.Time
	fired := until(t, 2*wakeCadence+time.Minute, func() bool {
		claims, runs := p.held(t, db)
		_, when, _ := strings.Cut(strings.Join(claims, ""), name+"@")
		parsed, err := time.Parse(time.RFC3339, when)
		at = parsed.UTC()
		return len(claims) == 1 && runs == "1" && err == nil
	})
	p.remove(t, name)
	if !fired {
		t.Fatal("AC-11 the schedule the guard armed did not fire within two cadences, or the guard did not handle it")
	}
	return at
}
