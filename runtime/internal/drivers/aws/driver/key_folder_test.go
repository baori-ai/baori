package driver_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore/awssm"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

const keysPathSetting = "BAORI_KEYS_PATH"

func settingsHeld(fake *fakeAWS, function string) map[string]any {
	environment, _ := fake.functions[function].config["Environment"].(map[string]any)
	variables, _ := environment["Variables"].(map[string]any)
	return variables
}

// secretGrants gives what a role policy grants of Secrets Manager, each action with the resources it names.
func secretGrants(t *testing.T, document string) map[string][]string {
	t.Helper()
	var policy struct {
		Statement []struct {
			Action   []string `json:"Action"`
			Resource []string `json:"Resource"`
		} `json:"Statement"`
	}
	if err := json.Unmarshal([]byte(document), &policy); err != nil {
		t.Fatal(err)
	}
	grants := map[string][]string{}
	for _, statement := range policy.Statement {
		for _, action := range statement.Action {
			if strings.HasPrefix(action, "secretsmanager:") || strings.Contains(action, "*") {
				grants[action] = append(grants[action], statement.Resource...)
			}
		}
	}
	return grants
}

// @obligation AC-30
// TestAC30EachEnvironmentKeepsItsServerKeysInAFolderOnlyItsOwnRoleReaches attaches staging and production: each
// function is told a key folder of its own, and its role may add, tag and read keys in that folder and no other, may
// list names, and may never replace or delete a key.
func TestAC30EachEnvironmentKeepsItsServerKeysInAFolderOnlyItsOwnRoleReaches(t *testing.T) {
	fake := newFakeAWS(t)
	_, refs, err := attachedPair(t, fake, nil)
	if err != nil {
		t.Fatal(err)
	}
	const scope = "arn:aws:secretsmanager:" + region + ":" + account + ":secret:"
	for name, ref := range refs {
		if told := settingsHeld(fake, ref.ID)[keysPathSetting]; told != awssm.Prefix+ref.ID {
			t.Fatalf("AC-30 %s's function is told the key folder %v, want %s", name, told, awssm.Prefix+ref.ID)
		}
		grants := secretGrants(t, fake.policies[ref.ID+"-role"])
		folder := scope + awssm.Prefix + ref.ID + "/*"
		for action, want := range map[string][]string{
			"secretsmanager:CreateSecret": {folder},
			"secretsmanager:TagResource":  {folder},
			"secretsmanager:GetSecretValue": {
				scope + "baori/" + ref.ID + "/*", folder, scope + "rds!cluster-*",
			},
			"secretsmanager:ListSecrets": {"*"},
		} {
			slices.Sort(want)
			held := slices.Sorted(slices.Values(grants[action]))
			if !slices.Equal(held, want) {
				t.Errorf("AC-30 %s's role holds %s on %v, want %v", name, action, held, want)
			}
			delete(grants, action)
		}
		if len(grants) != 0 {
			t.Errorf("AC-30 %s's role holds more of the secrets: %v", name, grants)
		}
	}
}

// @obligation AC-30
// TestAC30ADeployNeverMovesTheKeysOfAnEnvironmentThatExists attaches and deploys to an environment whose function was
// made before it was told a key folder: the function is still not told, so its guard goes on reading its keys where it
// stored them.
func TestAC30ADeployNeverMovesTheKeysOfAnEnvironmentThatExists(t *testing.T) {
	fake := newFakeAWS(t)
	_, refs, err := attachedPair(t, fake, nil)
	if err != nil {
		t.Fatal(err)
	}
	ref := refs[envName]
	delete(settingsHeld(fake, ref.ID), keysPathSetting)
	before := len(settingsHeld(fake, ref.ID))
	h, refs, err := attachedPair(t, fake, nil)
	if err != nil || refs[envName] != ref {
		t.Fatalf("AC-30 the second attach gave %v, %v", refs, err)
	}
	image := h.trusted.Image(t, "registry.example/acme/agent", drivertest.Digest(7))
	if _, err := h.driver.Deploy(t.Context(), ref, image); err != nil {
		t.Fatal(err)
	}
	held := settingsHeld(fake, ref.ID)
	if told, set := held[keysPathSetting]; set {
		t.Fatalf("AC-30 a deploy moved the keys of an environment that exists to %v", told)
	}
	if held["BAORI_RELEASE_DIGEST"] != drivertest.Digest(7) || len(held) != before+1 {
		t.Fatalf("AC-30 the deploy left the settings %v", held)
	}
}
