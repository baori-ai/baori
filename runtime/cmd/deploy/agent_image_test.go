package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/deploy/agentimage"
	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	awsdriver "github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

const (
	customerRepo  = "123456789012.dkr.ecr.eu-west-3.amazonaws.com/agent"
	localAgent    = "acme/agent:local"
	registryPass  = "synthetic-registry-password"
	pushedDigestN = 7
	// pushedBefore is the digest the local engine knows the agent image by in the customer repository.
	pushedBefore = 8
	base1        = "sha256:base-1"
	base2        = "sha256:base-2"
)

// dockerAPI is an httptest Docker Engine API on a unix socket: it serves image inspect from its layer table, and
// records every tag and push with the X-Registry-Auth the push carried.
type dockerAPI struct {
	mu     sync.Mutex
	layers map[string][]string
	calls  []string
	auth   string
}

func (d *dockerAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	defer d.mu.Unlock()
	path := strings.TrimPrefix(r.URL.EscapedPath(), "/v1.43/images/")
	switch {
	case strings.HasSuffix(path, "/json"):
		name := strings.TrimSuffix(path, "/json")
		layers, found := d.layers[name]
		if !found {
			http.Error(w, `{"message":"no such image"}`, http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"RootFS": map[string]any{"Layers": layers},
			"RepoDigests": []string{
				"other.example/agent@" + drivertest.Digest(9), customerRepo + "@" + drivertest.Digest(pushedBefore),
			},
		})
	case strings.HasSuffix(path, "/tag"):
		d.calls = append(d.calls, "tag "+r.URL.Query().Get("repo")+":"+r.URL.Query().Get("tag"))
	case strings.HasSuffix(path, "/push"):
		d.calls = append(d.calls, "push "+strings.TrimSuffix(path, "/push"))
		d.auth = r.Header.Get("X-Registry-Auth")
		_, _ = w.Write([]byte(`{"status":"pushing"}` + "\n" + `{"aux":{"Digest":"` + drivertest.Digest(pushedDigestN) +
			`"}}` + "\n"))
	default:
		http.Error(w, `{"message":"not served"}`, http.StatusNotFound)
	}
}

func (d *dockerAPI) seen() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.calls)
}

// serveDocker starts the Docker Engine API stand-in and points deploy's socket setting at it.
func serveDocker(t *testing.T, b *bench, layers map[string][]string) *dockerAPI {
	t.Helper()
	dir, err := os.MkdirTemp("", "dk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", filepath.Join(dir, "e.sock"))
	if err != nil {
		t.Fatal(err)
	}
	api := &dockerAPI{layers: layers}
	server := httptest.NewUnstartedServer(api)
	_ = server.Listener.Close()
	server.Listener = listener
	server.Start()
	t.Cleanup(server.Close)
	b.env[SocketKey] = filepath.Join(dir, "e.sock")
	return api
}

// serveECR answers GetAuthorizationToken with a synthetic token, through the driver's endpoint seam.
func serveECR(t *testing.T, b *bench) *int {
	t.Helper()
	calls := 0
	token := base64.StdEncoding.EncodeToString([]byte("AWS:" + registryPass))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		_, _ = w.Write([]byte(`{"authorizationData":[{"authorizationToken":"` + token + `","expiresAt":1700000000,` +
			`"proxyEndpoint":"https://` + strings.Split(customerRepo, "/")[0] + `"}]}`))
	}))
	t.Cleanup(server.Close)
	b.env[aws.EndpointKey] = server.URL
	b.env["AWS_ACCESS_KEY_ID"], b.env["AWS_SECRET_ACCESS_KEY"] = "synthetic-access", "synthetic-secret"
	return &calls
}

// agentFake is the AWS driver at deploy's seam: Deploy checks the image with the key the target was built with, as
// the driver does, and each attach records the base image the function is created from.
type agentFake struct {
	awsFake
	missing  []string
	key      cryptojob.PublicKey
	base     func(string) string
	keys     []cryptojob.PublicKey
	attached []string
}

func (a *agentFake) VerifyAccess(context.Context, drivers.Credentials) (drivers.Access, error) {
	return drivers.Access{Missing: a.missing}, nil
}

func (a *agentFake) AttachEnvironment(ctx context.Context, l drivers.LocationRef, e drivers.Environment,
) (drivers.EnvironmentRef, error) {
	a.attached = append(a.attached, a.base(awsdriver.KeyBaseImage))
	return a.awsFake.AttachEnvironment(ctx, l, e)
}

func (a *agentFake) Deploy(ctx context.Context, e drivers.EnvironmentRef, image drivers.ImageRef,
) (drivers.Release, error) {
	if err := imagesig.CheckImage(a.key, image.Repository, image.Digest, image.Payload, image.Signature); err != nil {
		return drivers.Release{}, err
	}
	return a.awsFake.Deploy(ctx, e, image)
}

func agentBench(t *testing.T) (*bench, *agentFake) {
	t.Helper()
	b := newBench(t)
	fake := &agentFake{}
	b.deps.Targets["aws"] = func(o Options) (drivers.Driver, error) {
		fake.key, fake.base, fake.keys = o.Key, baseImageOf(o), append(fake.keys, o.Key)
		return fake, nil
	}
	b.env[awsdriver.KeyBaseImage] = customerRepo
	return b, fake
}

func runtimeRef() string { return runtimeRepo + "@" + drivertest.Digest(1) }

// AC-2: an agent image whose layers do not start with the pinned runtime's is refused before any tag, login or push.
func TestAC2AnAgentImageNotBuiltFromThePinIsRefusedBeforeAnyPush(t *testing.T) {
	b, _ := agentBench(t)
	tokens := serveECR(t, b)
	cases := map[string][]string{
		"other base layers": {"sha256:other", "sha256:project"},
		"fewer layers":      {base1},
	}
	for name, agent := range cases {
		t.Run(name, func(t *testing.T) {
			api := serveDocker(t, b, map[string][]string{
				runtimeRef(): {base1, base2}, localAgent: agent,
			})
			result, code, out := b.run(t, append(awsArgs(), "--push", localAgent))
			if code != exitRefused || result.Step != StepPush || result.Code != chain.CodeDeployPinMismatch ||
				!strings.Contains(result.Message, "not built FROM the pinned runtime") ||
				strings.Count(result.Message, ". ") > 0 {
				t.Fatalf("AC-2 got %d %+v, want one sentence refusing the FROM proof", code, result)
			}
			if calls := api.seen(); len(calls) != 0 || *tokens != 0 || strings.Contains(out, registryPass) {
				t.Fatalf("AC-2 a refused image reached %v with %d token calls", calls, *tokens)
			}
		})
	}
}

// AC-2: an agent image FROM the pin is tagged and pushed with the in-memory login, and the pushed digest is printed.
func TestAC2AnAgentImageFromThePinIsPushedAndItsDigestPrinted(t *testing.T) {
	b, _ := agentBench(t)
	tokens := serveECR(t, b)
	api := serveDocker(t, b, map[string][]string{
		runtimeRef(): {base1, base2}, localAgent: {base1, base2, appLayer},
	})
	result, code, out := b.run(t, append(awsArgs(), "--push", localAgent))
	tag := agentimage.TagOf([]string{base1, base2, appLayer})
	want := []string{"tag " + customerRepo + ":" + tag, "push " + customerRepo}
	if code != 0 || result.Pushed != customerRepo+"@"+drivertest.Digest(pushedDigestN) ||
		!slices.Equal(api.seen(), want) || *tokens != 1 {
		t.Fatalf("AC-2 got %d %+v, calls %v, want %v", code, result, api.seen(), want)
	}
	login, err := agentimage.LoginOf(api.auth)
	if err != nil || login.Password != registryPass || login.Username != "AWS" {
		t.Fatalf("AC-2 the push carried %v, %v", login, err)
	}
	if strings.Contains(out, registryPass) || strings.Contains(out, api.auth) {
		t.Fatal("AC-2 the registry login was printed")
	}
}

// AC-2: a push with a missing right is refused before the engine is read, naming the right and printing the policy.
func TestAC2APushMissingARightIsRefusedNamingItWithThePolicy(t *testing.T) {
	b, fake := agentBench(t)
	fake.missing = []string{"ecr:PutImage"}
	api := serveDocker(t, b, map[string][]string{})
	result, code, _ := b.run(t, append(awsArgs(), flagAccount, "123456789012", "--push", localAgent))
	if code != exitRefused || result.Code != CodeAccess || !strings.Contains(result.Message, "ecr:PutImage") ||
		!strings.Contains(result.Recover, "ecr:PutImage") || !strings.Contains(result.Recover, "Statement") ||
		len(api.seen()) != 0 {
		t.Fatalf("AC-2 got %d %+v, calls %v", code, result, api.seen())
	}
	if result, _, _ := b.run(t, append(awsArgs(), printPinFlag)); result.Code != CodeAccess {
		t.Fatalf("AC-2 --print-pin ran with a missing right: %+v", result)
	}
	fake.missing = nil
	if result, code, _ := b.run(t, append(awsArgs(), printPinFlag)); code != 0 || result.Pin != runtimeRef() {
		t.Fatalf("AC-2 --print-pin gave %d %+v, want the pinned runtime", code, result)
	}
}

// signedAgent writes the payload, signature and key files of an agent image that binds runtime, signed by signer,
// and gives the deploy arguments.
func signedAgent(t *testing.T, b *bench, signer, keyOf *drivertest.Signer, runtime string) []string {
	t.Helper()
	return signedAgentIn(t, b, signedAt{repo: customerRepo, signer: signer, keyOf: keyOf, runtime: runtime}, awsArgs())
}

// signedAt is an agent image to sign: its repository, the signer, the key deploy is given and the runtime it binds.
type signedAt struct {
	repo          string
	signer, keyOf *drivertest.Signer
	runtime       string
}

// signedAgentIn writes the files of agent image pushedDigestN in the repository and adds them to args.
func signedAgentIn(t *testing.T, b *bench, at signedAt, args []string) []string {
	t.Helper()
	var payload ImagePayload
	payload.Critical.Identity.Reference = at.repo
	payload.Critical.Image.Digest = drivertest.Digest(pushedDigestN)
	payload.Critical.Type = imagesig.SimpleSigningType
	payload.Optional = map[string]string{RuntimeDigestKey: at.runtime}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return append(args, "--image", at.repo+"@"+drivertest.Digest(pushedDigestN),
		"--image-payload", b.file(t, "agent.json", body), "--image-signature", b.file(t, "agent.sig",
			at.signer.Sign(t, body)), "--image-key", b.file(t, "customer.pub", at.keyOf.PublicPEM(t)))
}

// AC-3: a payload binding another runtime, or a signature the --image-key does not verify, is refused before attach.
func TestAC3ASignedAgentImageThatDoesNotMatchThePinOrKeyIsRefusedBeforeCreateFunction(t *testing.T) {
	b, fake := agentBench(t)
	customer := drivertest.NewSigner(t)
	cases := map[string][]string{
		"another runtime bound": signedAgent(t, b, customer, customer, drivertest.Digest(9)),
		"no runtime bound":      signedAgent(t, b, customer, customer, ""),
		"signed by another key": signedAgent(t, b, b.other, customer, drivertest.Digest(1)),
		"signed by Baori's key": signedAgent(t, b, b.trusted, customer, drivertest.Digest(1)),
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			result, code, _ := b.run(t, args)
			if code != exitRefused || result.Step != StepImage || result.Code != chain.CodeDeployPinMismatch {
				t.Fatalf("AC-3 got %d %+v, want the agent image refused", code, result)
			}
		})
	}
	if len(fake.attached) != 0 || len(fake.installs) != 0 {
		t.Fatalf("AC-3 a refused agent image reached attach %v or deploy %v", fake.attached, fake.installs)
	}
}

// AC-4: a valid signed agent image creates the function from repo@sha256 and is deployed under the customer key,
// while the connector keeps the release key; a base image digest unequal to the pin is refused.
func TestAC4AValidSignedAgentImageIsDeployedByDigestFromAttachOn(t *testing.T) {
	b, fake := agentBench(t)
	customer := drivertest.NewSigner(t)
	agent := customerRepo + "@" + drivertest.Digest(pushedDigestN)
	result, code, _ := b.run(t, signedAgent(t, b, customer, customer, drivertest.Digest(1)))
	want := []string{"deploy production " + agent, "connector production-connector " + connRepo + "@" +
		drivertest.Digest(101)}
	if code != 0 || result.Digest != drivertest.Digest(pushedDigestN) || !slices.Equal(fake.installs, want) {
		t.Fatalf("AC-4 got %d %+v, installs %v, want %v", code, result, fake.installs, want)
	}
	if len(fake.attached) < 1 || fake.attached[0] != agent || strings.Contains(fake.attached[0], ":agent-") {
		t.Fatalf("AC-4 the function was created from %v, want %s", fake.attached, agent)
	}
	if len(fake.keys) != 2 || fake.keys[0].ID != customer.Public().ID || fake.keys[1].ID != b.trusted.Public().ID {
		t.Fatal("AC-4 the agent image was not checked with the customer key and the connector with the release key")
	}
}

// AC-4: a base image digest unequal to the pin, or an agent image outside the customer repository, is refused.
func TestAC4ABaseImageDigestOtherThanThePinOrAnotherRepositoryIsRefused(t *testing.T) {
	b, fake := agentBench(t)
	customer := drivertest.NewSigner(t)
	b.env[awsdriver.KeyBaseImage] = customerRepo + "@" + drivertest.Digest(9)
	if result, code, _ := b.run(t, signedAgent(t, b, customer, customer, drivertest.Digest(1))); code != exitRefused ||
		result.Code != chain.CodeDeployPinMismatch || result.Step != StepPin {
		t.Fatalf("AC-4 a base image digest unequal to the pin gave %d %+v", code, result)
	}
	b.env[awsdriver.KeyBaseImage] = "123456789012.dkr.ecr.eu-west-3.amazonaws.com/other"
	if result, _, _ := b.run(t, signedAgent(t, b, customer, customer, drivertest.Digest(1))); result.Step != StepImage {
		t.Fatalf("AC-4 an agent image outside the customer repository gave %+v", result)
	}
	if len(fake.attached) != 0 {
		t.Fatalf("AC-4 a refused agent image reached attach %v", fake.attached)
	}
}

// AC-4: the AWS target gives the image being installed, by digest, as the function's base image.
func TestAC4TheAWSTargetCreatesTheFunctionFromTheImageByDigest(t *testing.T) {
	image := drivers.ImageRef{Repository: customerRepo, Digest: drivertest.Digest(pushedDigestN)}
	env := baseImageOf(Options{Image: image, Env: func(string) string { return customerRepo }})
	if got := env(awsdriver.KeyBaseImage); got != customerRepo+"@"+drivertest.Digest(pushedDigestN) {
		t.Fatalf("AC-4 the base image is %q", got)
	}
	if got := baseImageOf(Options{Env: func(string) string { return customerRepo }})(awsdriver.KeyBaseImage); got !=
		customerRepo {
		t.Fatalf("AC-4 with no image the base image setting is %q", got)
	}
	if engine := localEngine(func(string) string { return "" }); engine == nil {
		t.Fatal("AC-4 no local engine")
	}
}
