package agentimage_test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/deploy/agentimage"
	dockerengine "github.com/baori-ai/baori/runtime/internal/egret/engine"
)

const agentName = "agent"

const digest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// engine is the Docker Engine at the package's seam: layers by name, and every tag and push recorded.
type engine struct {
	layers map[string][]string
	calls  []string
}

func (e *engine) Layers(_ context.Context, image string) ([]string, error) {
	layers, found := e.layers[image]
	if !found {
		return nil, errors.New("no such image")
	}
	return layers, nil
}

func (e *engine) TagImage(_ context.Context, _, repository, tag string) error {
	e.calls = append(e.calls, "tag "+repository+":"+tag)
	return nil
}

func (e *engine) PushImage(_ context.Context, ref string, _ dockerengine.RegistryAuth) (string, error) {
	e.calls = append(e.calls, "push "+ref)
	return digest, nil
}

// AC-2: the FROM proof is a layer prefix: missing, shorter or different runtime layers refuse before any login.
func TestAC2TheFromProofIsALayerPrefixAndRefusesBeforeAnyLogin(t *testing.T) {
	logins := 0
	login := func(context.Context) (dockerengine.RegistryAuth, error) {
		logins++
		return dockerengine.RegistryAuth{}, nil
	}
	for name, layers := range map[string]map[string][]string{
		"different":     {"rt": {"a", "b"}, agentName: {"a", "c", "d"}},
		"shorter":       {"rt": {"a", "b"}, agentName: {"a"}},
		"empty runtime": {"rt": {}, agentName: {"a"}},
		"no agent":      {"rt": {"a"}},
	} {
		e := &engine{layers: layers}
		if _, err := agentimage.Push(t.Context(), e, "rt", agentName, "repo", login); err == nil || len(e.calls) != 0 {
			t.Errorf("AC-2 %s: %v, calls %v", name, err, e.calls)
		}
	}
	e := &engine{layers: map[string][]string{"rt": {"a"}, agentName: {"a", "b"}}}
	if _, err := agentimage.Push(t.Context(), e, "rt", agentName, "", login); !errors.Is(err, agentimage.ErrNoRepository) {
		t.Errorf("AC-2 no repository gave %v", err)
	}
	pushed, err := agentimage.Push(t.Context(), e, "rt", agentName, "repo", login)
	if err != nil || pushed != "repo@"+digest || logins != 1 || len(e.calls) != 2 {
		t.Fatalf("AC-2 a FROM image gave %q, %v, %d logins, %v", pushed, err, logins, e.calls)
	}
}

// AC-4: the customer repository setting is a name, with or without a digest, never a tag.
func TestAC4TheCustomerRepositorySettingIsANameNeverATag(t *testing.T) {
	for _, named := range []string{"host:5000/agent", "repo/agent@" + digest} {
		if _, _, err := agentimage.Repository(named); err != nil {
			t.Errorf("AC-4 %q refused: %v", named, err)
		}
	}
	for _, named := range []string{"repo/agent:latest", "repo@sha256:short", "", "@" + digest} {
		if _, _, err := agentimage.Repository(named); !errors.Is(err, agentimage.ErrBadRepository) {
			t.Errorf("AC-4 %q gave %v", named, err)
		}
	}
}

// AC-2: the login reads the X-Registry-Auth form and its refusal never quotes it.
func TestAC2TheLoginReadsTheRegistryAuthFormAndNeverQuotesIt(t *testing.T) {
	header := base64.URLEncoding.EncodeToString([]byte(`{"username":"AWS","password":"synthetic-pass",` +
		`"serveraddress":"https://r.example"}`))
	auth, err := agentimage.LoginOf(header)
	if err != nil || auth.Password != "synthetic-pass" || strings.Contains(fmt.Sprint(auth), "synthetic-pass") {
		t.Fatalf("AC-2 the login is %v, %v", auth, err)
	}
	bad := base64.URLEncoding.EncodeToString([]byte(`{"password":"synthetic-pass"}`))
	if _, err := agentimage.LoginOf(bad); !errors.Is(err, agentimage.ErrBadLogin) ||
		strings.Contains(err.Error(), "synthetic-pass") {
		t.Fatalf("AC-2 a login with no user gave %v", err)
	}
	if agentimage.TagOf([]string{"a"}) == agentimage.TagOf([]string{"b"}) || !strings.HasPrefix(
		agentimage.TagOf(nil), "agent-") {
		t.Fatal("AC-2 the tag is not drawn from the layers")
	}
	if agentimage.GrantPolicy("123456789012", "repo/agent") != "" ||
		agentimage.RegionOf("123456789012.dkr.ecr.eu-west-3.amazonaws.com/a", "x") != "eu-west-3" {
		t.Fatal("AC-2 the policy or region of a repository is wrong")
	}
}
