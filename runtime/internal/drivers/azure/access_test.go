package azure_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/azure"
)

func permissions(entries ...map[string][]string) string {
	value := []map[string][]string{}
	for _, entry := range entries {
		full := map[string][]string{keyActions: {}, keyNot: {}, keyData: {}, "notDataActions": {}}
		for key, list := range entry {
			full[key] = list
		}
		value = append(value, full)
	}
	raw, _ := json.Marshal(map[string]any{keyValue: value})
	return string(raw)
}

func verify(t *testing.T, perms string) (drivers.Access, error) {
	t.Helper()
	f := newFakeARM(t)
	f.perms = perms
	return newHarness(t, f).driver.VerifyAccess(t.Context(), drivers.Credentials{Source: source})
}

// @obligation AC-42
// @obligation SV-72
func TestAC42ARoleOfExactlyTheNeededActionsLacksNothingAndGrantsNothingExtra(t *testing.T) {
	access, err := verify(t, permissions(map[string][]string{
		keyActions: azure.Needed(), keyData: azure.NeededData(),
	}))
	if err != nil || len(access.Missing) != 0 || len(access.Extra) != 0 {
		t.Fatalf("got %+v %v, want nothing missing and nothing extra", access, err)
	}
}

// @obligation AC-42
// @obligation SV-72
func TestAC42ContributorWildcardsAndNotActionsNameTheRoleAssignmentWriteAndTheRegistryDataMissing(t *testing.T) {
	access, err := verify(t, permissions(map[string][]string{
		keyActions: {"*"}, keyNot: {"Microsoft.Authorization/*/Delete", "microsoft.authorization/*/write"},
	}))
	want := []string{
		"Microsoft.Authorization/roleAssignments/write", "Microsoft.ContainerRegistry/registries/push/write",
		"Microsoft.ContainerRegistry/registries/pull/read",
	}
	if err != nil || !slices.Equal(access.Missing, want) || len(access.Extra) != 0 {
		t.Fatalf("got %+v %v, want exactly %v missing", access, err, want)
	}
}

// @obligation AC-42
// @obligation SV-72
func TestAC42AnOwnerGrantOfEveryActionLacksOnlyTheDataActionsAndIsReportedAsExtra(t *testing.T) {
	access, err := verify(t, permissions(map[string][]string{keyActions: {"*"}}))
	if err != nil || len(access.Missing) != 2 || !slices.Equal(access.Extra, []string{"*"}) {
		t.Fatalf("got %+v %v", access, err)
	}
}

// @obligation AC-42
// @obligation SV-72
func TestAC42WildcardsInTheMiddleAndAtTheStartMatchAndANotActionOnlyCancelsItsOwnEntry(t *testing.T) {
	access, err := verify(t, permissions(
		map[string][]string{keyActions: {"Microsoft.App/*", "*/read"}, keyNot: {"Microsoft.App/jobs/*/action"}},
		map[string][]string{keyActions: {"Microsoft.App/jobs/start/*"}, keyData: {"Microsoft.ContainerRegistry/*/write"}},
	))
	if err != nil {
		t.Fatal(err)
	}
	for _, kept := range []string{
		"Microsoft.App/jobs/start/action", "Microsoft.App/containerApps/write",
		"Microsoft.ContainerRegistry/registries/read", "Microsoft.ContainerRegistry/registries/push/write",
	} {
		if slices.Contains(access.Missing, kept) {
			t.Errorf("%s is named missing though a wildcard grants it: %v", kept, access.Missing)
		}
	}
	for _, lacking := range []string{
		"Microsoft.Resources/subscriptions/resourceGroups/write",
		"Microsoft.ContainerRegistry/registries/pull/read", "Microsoft.Authorization/roleAssignments/write",
	} {
		if !slices.Contains(access.Missing, lacking) {
			t.Errorf("%s is not named missing though nothing grants it: %v", lacking, access.Missing)
		}
	}
}

// @obligation AC-42
// @obligation SV-72
func TestAC42PermissionsOnASecondPageCountToo(t *testing.T) {
	f := newFakeARM(t)
	f.perms = strings.Replace(permissions(map[string][]string{keyActions: azure.Needed()}), `{"value"`,
		`{"nextLink":"`+f.server.URL+`/subscriptions/`+subscription+
			`/providers/Microsoft.Authorization/permissions?api-version=2022-04-01&page=2","value"`, 1)
	f.permsP2 = permissions(map[string][]string{keyData: azure.NeededData()})
	access, err := newHarness(t, f).driver.VerifyAccess(t.Context(), drivers.Credentials{Source: source})
	if err != nil || len(access.Missing) != 0 {
		t.Fatalf("got %+v %v, want both pages counted", access, err)
	}
}

// @obligation AC-42
// @obligation SV-72
func TestAC42CredentialsThatCannotSignInOrAreNotSetAreRefusedWithoutNamingTheirValues(t *testing.T) {
	f := newFakeARM(t)
	h := newHarness(t, f)
	for _, source := range []string{"vault", "env:"} {
		if _, err := h.driver.VerifyAccess(t.Context(), drivers.Credentials{Source: source}); err == nil {
			t.Errorf("the source %q was accepted", source)
		}
	}
	_, err := h.driver.VerifyAccess(t.Context(), drivers.Credentials{Source: "env:OTHER_"})
	if err == nil || !strings.Contains(err.Error(), azure.KeySubscription) {
		t.Errorf("got %v, want a refusal naming %s", err, azure.KeySubscription)
	}
	wrong := newHarness(t, f)
	wrong.fake.perms = permissions()
	if _, err := wrong.driver.VerifyAccess(t.Context(), drivers.Credentials{Source: "env:ACME_"}); err != nil {
		t.Errorf("an empty grant was refused: %v", err)
	}
}
