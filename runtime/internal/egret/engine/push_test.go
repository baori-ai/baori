package engine_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/egret/engine"
)

const (
	pushedDigest = "sha256:" + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	registry     = "123456789012.dkr.ecr.eu-west-1.amazonaws.com"
	agentRepo    = registry + "/team/agent"
	syntheticPw  = "synthetic-registry-token"
)

// pushEngine is an httptest Docker Engine API: it records each call's path, query and X-Registry-Auth header, and
// answers with a fixed body.
type pushEngine struct {
	mu    sync.Mutex
	paths []string
	auth  string
	body  string
}

func (p *pushEngine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	p.paths = append(p.paths, r.Method+" "+r.URL.EscapedPath()+"?"+r.URL.RawQuery)
	p.auth = r.Header.Get("X-Registry-Auth")
	p.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_, _ = fmt.Fprint(w, p.body)
}

func pushClient(t *testing.T, body string) (*engine.Client, *pushEngine) {
	t.Helper()
	fake := &pushEngine{body: body}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	address := strings.TrimPrefix(server.URL, "http://")
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", address)
	}
	return engine.Over(&http.Transport{DialContext: dial}), fake
}

func auth() engine.RegistryAuth {
	return engine.RegistryAuth{Username: "AWS", Password: syntheticPw, ServerAddress: registry}
}

func TestAC39PushImageGivesThePushedManifestDigest(t *testing.T) {
	stream := `{"status":"The push refers to repository [` + agentRepo + `]"}` + "\n" +
		`{"status":"Pushed","progressDetail":{},"id":"5f70bf18a086"}` + "\n" +
		`{"status":"v1: digest: ` + pushedDigest + ` size: 1570"}` + "\n" +
		`{"progressDetail":{},"aux":{"Tag":"v1","Digest":"` + pushedDigest + `","Size":1570}}` + "\n"
	client, fake := pushClient(t, stream)
	digest, err := client.PushImage(context.Background(), agentRepo+":v1", auth())
	if err != nil {
		t.Fatal(err)
	}
	if digest != pushedDigest {
		t.Fatalf("digest = %q, want %q", digest, pushedDigest)
	}
	want := "POST /v1.43/images/" + agentRepo + "/push?tag=v1"
	if len(fake.paths) != 1 || fake.paths[0] != want {
		t.Fatalf("calls = %v, want [%s]", fake.paths, want)
	}
	decoded, err := base64.URLEncoding.DecodeString(fake.auth)
	if err != nil {
		t.Fatalf("X-Registry-Auth is not base64url: %v", err)
	}
	var sent engine.RegistryAuth
	if err := json.Unmarshal(decoded, &sent); err != nil || sent != auth() {
		t.Fatalf("X-Registry-Auth = %s, want the auth as JSON", decoded)
	}
}

func TestAC39PushImageReadsTheDigestFromTheStatusLine(t *testing.T) {
	client, _ := pushClient(t, `{"status":"latest: digest: `+pushedDigest+` size: 9"}`+"\n")
	digest, err := client.PushImage(context.Background(), "localhost:5000/agent", auth())
	if err != nil || digest != pushedDigest {
		t.Fatalf("digest, err = %q, %v", digest, err)
	}
}

func TestAC39AnErrorLineInThePushStreamFails(t *testing.T) {
	stream := `{"status":"Preparing","id":"5f70bf18a086"}` + "\n" +
		`{"errorDetail":{"message":"denied: not authorized"},"error":"denied: not authorized"}` + "\n"
	client, _ := pushClient(t, stream)
	digest, err := client.PushImage(context.Background(), agentRepo+":v1", auth())
	if err == nil || !strings.Contains(err.Error(), "denied: not authorized") || digest != "" {
		t.Fatalf("digest, err = %q, %v, want the engine's error", digest, err)
	}
	if strings.Contains(err.Error(), syntheticPw) {
		t.Fatal("the push error shows the registry password")
	}
}

func TestAC39APushWithNoDigestFails(t *testing.T) {
	client, _ := pushClient(t, `{"status":"Pushed"}`+"\n")
	if _, err := client.PushImage(context.Background(), agentRepo, auth()); !errors.Is(err, engine.ErrNoDigest) {
		t.Fatalf("err = %v, want ErrNoDigest", err)
	}
	broken, _ := pushClient(t, `{"status":`)
	if _, err := broken.PushImage(context.Background(), agentRepo, auth()); err == nil {
		t.Fatal("a stream that does not read passed")
	}
}

func TestAC39TheRegistryAuthNeverPrintsItsPassword(t *testing.T) {
	for _, shown := range []string{fmt.Sprint(auth()), fmt.Sprintf("%v %+v %#v %s", auth(), auth(), auth(), auth())} {
		if strings.Contains(shown, syntheticPw) {
			t.Fatalf("formatted auth shows the password: %s", shown)
		}
	}
}

func TestAC39LayersGivesRootFSLayers(t *testing.T) {
	client, fake := pushClient(t, `{"Id":"sha256:abc","RootFS":{"Type":"layers","Layers":["sha256:aa","sha256:bb"]}}`)
	layers, err := client.Layers(context.Background(), agentRepo+":v1")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(layers, ",") != "sha256:aa,sha256:bb" {
		t.Fatalf("layers = %v", layers)
	}
	if fake.paths[0] != "GET /v1.43/images/"+agentRepo+":v1/json?" {
		t.Fatalf("call = %s", fake.paths[0])
	}
}

// @obligation AC-103
func TestAC103PushedAsGivesTheDigestAnImageHasInOneRepositoryOnly(t *testing.T) {
	client, _ := pushClient(t, `{"RepoDigests":["other.example/agent@sha256:aa","`+agentRepo+`@sha256:bb"]}`)
	for repository, want := range map[string]string{agentRepo: "sha256:bb", "other.example": ""} {
		if got, err := client.PushedAs(context.Background(), agentRepo+":v1", repository); err != nil || got != want {
			t.Errorf("AC-103 in %s the image is %q, %v, want %q", repository, got, err, want)
		}
	}
	silent, _ := pushClient(t, "no json")
	if got, err := silent.PushedAs(context.Background(), agentRepo+":v1", agentRepo); err == nil || got != "" {
		t.Errorf("AC-103 an engine that does not answer gave %q, %v", got, err)
	}
}
