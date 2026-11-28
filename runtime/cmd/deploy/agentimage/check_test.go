package agentimage_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/deploy/agentimage"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	dockerengine "github.com/baori-ai/baori/runtime/internal/egret/engine"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

const customerRepo = "123456789012.dkr.ecr.eu-west-1.amazonaws.com/agents"

// signedFiles writes the payload binding runtime, signed by signer, and the key of keyOf, and gives their paths.
func signedFiles(t *testing.T, signer, keyOf *drivertest.Signer, runtime string) agentimage.Files {
	t.Helper()
	payload := map[string]any{
		"critical": map[string]any{
			"identity": map[string]string{"docker-reference": customerRepo},
			"image":    map[string]string{"docker-manifest-digest": drivertest.Digest(2)},
			"type":     imagesig.SimpleSigningType,
		},
		"optional": map[string]string{agentimage.RuntimeDigestKey: runtime},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	return agentimage.Files{
		Payload: write("agent.json", body), Signature: write("agent.sig", signer.Sign(t, body)),
		Key: write("customer.pub", keyOf.PublicPEM(t)),
	}
}

func TestAC3ASignedAgentImageIsReadAndPassesOnlyWithTheCustomerKeyAndThePinnedRuntime(t *testing.T) {
	customer, other := drivertest.NewSigner(t), drivertest.NewSigner(t)
	pinned := drivertest.Digest(1)
	image := customerRepo + "@" + drivertest.Digest(2)
	signed, err := agentimage.Read(image, signedFiles(t, customer, customer, pinned))
	if err != nil || signed.Image.Repository != customerRepo || signed.Image.Digest != drivertest.Digest(2) {
		t.Fatalf("AC-3 reading a signed agent image gave %+v, %v", signed.Image, err)
	}
	if err := agentimage.Check(signed, pinned, customerRepo); err != nil {
		t.Errorf("AC-3 a signed agent image binding the pin was refused: %v", err)
	}
	if err := agentimage.Check(signed, pinned, "123456789012.dkr.ecr.eu-west-1.amazonaws.com/other"); !errors.Is(
		err, agentimage.ErrOtherRepository) {
		t.Errorf("AC-3 an image outside the customer repository gave %v", err)
	}
	if err := agentimage.Check(signed, drivertest.Digest(9), ""); !errors.Is(err, agentimage.ErrRuntimeMismatch) {
		t.Errorf("AC-3 an image binding another runtime gave %v", err)
	}
	forged, err := agentimage.Read(image, signedFiles(t, other, customer, pinned))
	if err != nil {
		t.Fatal(err)
	}
	if err := agentimage.Check(forged, pinned, ""); !errors.Is(err, imagesig.ErrWrongKey) {
		t.Errorf("AC-3 an image signed by another key gave %v", err)
	}
}

func TestAC3AnAgentImageNamedByTagOrWithAnUnreadableFileIsRefused(t *testing.T) {
	customer := drivertest.NewSigner(t)
	files := signedFiles(t, customer, customer, drivertest.Digest(1))
	image := customerRepo + "@" + drivertest.Digest(2)
	if _, err := agentimage.Read(customerRepo+":latest", files); !errors.Is(err, imagesig.ErrTagOnly) {
		t.Errorf("AC-3 an image named by tag gave %v", err)
	}
	missing := filepath.Join(t.TempDir(), "missing")
	for name, broken := range map[string]agentimage.Files{
		"payload":   {Payload: missing, Signature: files.Signature, Key: files.Key},
		"signature": {Payload: files.Payload, Signature: missing, Key: files.Key},
		"key":       {Payload: files.Payload, Signature: files.Signature, Key: missing},
	} {
		if _, err := agentimage.Read(image, broken); !errors.Is(err, agentimage.ErrUnreadableFile) {
			t.Errorf("AC-3 an unreadable %s file gave %v", name, err)
		}
	}
	notKey := agentimage.Files{Payload: files.Payload, Signature: files.Signature, Key: files.Payload}
	if _, err := agentimage.Read(image, notKey); err == nil || !strings.Contains(err.Error(), "--image-key") {
		t.Errorf("AC-3 a key file that is not a PEM key gave %v", err)
	}
}

// ecrAt is an ECR endpoint in a test answering every call with the status and body given.
func ecrAt(t *testing.T, status int, answer string) func(string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(server.Close)
	return func(key string) string {
		if key == aws.EndpointKey {
			return server.URL
		}
		return "synthetic-" + strings.ToLower(key)
	}
}

func TestAC2TheRegistryLoginComesFromOneTokenCallAndARefusalStopsThePush(t *testing.T) {
	token := base64.StdEncoding.EncodeToString([]byte("AWS:synthetic-registry-pass"))
	answer := `{"authorizationData":[{"authorizationToken":"` + token + `","expiresAt":1.7e9,` +
		`"proxyEndpoint":"https://123456789012.dkr.ecr.eu-west-1.amazonaws.com"}]}`
	auth, err := agentimage.ECRLogin(ecrAt(t, http.StatusOK, answer), "", "eu-west-1")(t.Context())
	if err != nil || auth.Username != "AWS" || auth.Password != "synthetic-registry-pass" ||
		!strings.Contains(auth.ServerAddress, "dkr.ecr") {
		t.Fatalf("AC-2 the registry login is %v, %v", auth.Username, err)
	}
	refused := ecrAt(t, http.StatusBadRequest, `{"__type":"AccessDeniedException"}`)
	if _, err := agentimage.ECRLogin(refused, "env", "eu-west-1")(t.Context()); err == nil {
		t.Error("AC-2 a refused token call gave a login")
	}
	if _, err := agentimage.ECRLogin(refused, "file", "eu-west-1")(t.Context()); err == nil {
		t.Error("AC-2 an unknown credentials source gave a login")
	}
	if _, err := agentimage.LoginOf("not base64 at all!"); !errors.Is(err, agentimage.ErrBadLogin) {
		t.Errorf("AC-2 a login that is not base64 gave %v", err)
	}
}

func TestAC2TheGrantPolicyNamesTheCustomerRepositoryAndTheRegionFallsBackOutsideECR(t *testing.T) {
	policy := agentimage.GrantPolicy("123456789012", customerRepo)
	if !strings.Contains(policy, "arn:aws:ecr:eu-west-1:123456789012:repository/agents") ||
		!strings.Contains(policy, agentimage.DeployerPlaceholder) {
		t.Errorf("AC-2 the grant policy is %s, want the repository arn and the deployer placeholder", policy)
	}
	if agentimage.GrantPolicy("210987654321", customerRepo) != "" {
		t.Error("AC-2 a repository in another account gave a grant policy")
	}
	if got := agentimage.RegionOf("registry.example/agents", "us-east-2"); got != "us-east-2" {
		t.Errorf("AC-2 a repository outside ECR gave region %q, want the fallback", got)
	}
}

// failing is an engine whose step named fails, recording every call that reached it.
type failing struct {
	engine
	step string
}

var errEngine = errors.New("the engine failed in the test")

func (f *failing) Layers(ctx context.Context, image string) ([]string, error) {
	if f.step == "layers" {
		return nil, errEngine
	}
	return f.engine.Layers(ctx, image)
}

func (f *failing) TagImage(ctx context.Context, image, repository, tag string) error {
	if f.step == "tag" {
		return errEngine
	}
	return f.engine.TagImage(ctx, image, repository, tag)
}

func (f *failing) PushImage(ctx context.Context, ref string, auth dockerengine.RegistryAuth) (string, error) {
	if f.step == "push" {
		return "", errEngine
	}
	return f.engine.PushImage(ctx, ref, auth)
}

func TestAC2AFailedReadTagLoginOrPushStopsThePushAndNamesTheStep(t *testing.T) {
	login := func(context.Context) (dockerengine.RegistryAuth, error) { return dockerengine.RegistryAuth{}, nil }
	noLogin := func(context.Context) (dockerengine.RegistryAuth, error) {
		return dockerengine.RegistryAuth{}, errEngine
	}
	for step, want := range map[string]string{
		"layers": "pinned runtime", "tag": "could not name", "login": "registry login", "push": "push to repo",
	} {
		f := &failing{engine: engine{layers: map[string][]string{"rt": {"a"}, agentName: {"a", "b"}}}, step: step}
		use := login
		if step == "login" {
			use = noLogin
		}
		if _, err := agentimage.Push(t.Context(), f, "rt", agentName, "repo", use); !errors.Is(err, errEngine) ||
			!strings.Contains(err.Error(), want) {
			t.Errorf("AC-2 a failed %s gave %v, want it named with %q", step, err, want)
		}
	}
}
