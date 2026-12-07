package driver_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

var (
	boundary    = driver.BoundaryARN(account)                        //nolint:gochecknoglobals // one fixed ARN
	runtimeRole = "baori-runtime-" + region                          //nolint:gochecknoglobals // one fixed name
	schedRole   = "baori-scheduler-" + region                        //nolint:gochecknoglobals // one fixed name
	location    = drivers.Location{Account: account, Region: region} //nolint:gochecknoglobals // one location
)

// boundaryDriver is a driver on the fake whose log is kept, so a test reads the roles it names.
func boundaryDriver(t *testing.T, fake *fakeAWS) (*driver.Driver, *recorder, *bytes.Buffer) {
	t.Helper()
	sent, logged := &recorder{base: http.DefaultTransport}, &bytes.Buffer{}
	made, err := driver.New(driver.Config{
		Env: env(fake.url), Credentials: drivers.Credentials{Source: source}, Key: drivertest.NewSigner(t).Public(),
		HTTP: &http.Client{Transport: sent, Timeout: time.Minute}, Log: slog.New(slog.NewTextHandler(logged, nil)),
		Retry: call.Retry{Jitter: func(time.Duration) time.Duration { return 0 }},
	})
	if err != nil {
		t.Fatal(err)
	}
	return made, sent, logged
}

// existingInstall is an account deployed before the boundary: both roles there, neither bounded, and the grant of
// that time, which allows the role writes whatever boundary a request names.
func existingInstall(t *testing.T) *fakeAWS {
	t.Helper()
	fake := newFakeAWS(t)
	fake.roles[runtimeRole] = map[string]string{tagOwner: company}
	fake.roles[schedRole] = map[string]string{tagOwner: company}
	fake.unbounded = true
	for _, action := range boundedWrites() {
		fake.granted[action] = true
	}
	return fake
}

func changes(r *recorder) int { _, n := r.count(sent.change); return n }

// @obligation SD-03
// TestAC10ScopedPolicyConditionsRoleWritesOnTheBoundary reads the rendered policy: the four role writes sit
// in one statement on the baori- roles with the boundary condition and nowhere else, removing the boundary and editing
// the boundary policy are denied, the boundary allows what both roles hold, and CreateLocation sends the boundary.
func TestAC10ScopedPolicyConditionsRoleWritesOnTheBoundary(t *testing.T) {
	document := scoped(t)
	for _, action := range boundedWrites() {
		got := statementOf(t, document, action)
		if got.Effect != effectAllow || got.Resource != baoriRoles || len(got.Condition) != 1 ||
			!slices.Equal(got.Condition["StringEquals"]["iam:PermissionsBoundary"], []string{boundary}) {
			t.Fatalf("AC-10 %s sits on %+v", action, got)
		}
	}
	boundaryEditsDenied(t, document)
	boundaryCoversBothRoles(t)
	fake := newFakeAWS(t)
	made, _, _ := boundaryDriver(t, fake)
	if _, err := made.CreateLocation(t.Context(), location); err != nil {
		t.Fatal(err)
	}
	if fake.boundaries[runtimeRole] != boundary || fake.boundaries[schedRole] != boundary {
		t.Fatalf("AC-10 the roles were made with the boundaries %v", fake.boundaries)
	}
}

// boundaryEditsDenied proves removing the boundary from a baori- role and every edit of the boundary policy are denied
// and no Allow names the boundary policy.
func boundaryEditsDenied(t *testing.T, document driver.PolicyDocument) {
	t.Helper()
	removal := statementOf(t, document, "iam:DeleteRolePermissionsBoundary")
	if removal.Effect != effectDeny || removal.Resource != baoriRoles {
		t.Fatalf("AC-10 the boundary removal is %+v", removal)
	}
	for _, edit := range []string{
		"iam:CreatePolicyVersion", "iam:DeletePolicyVersion", "iam:SetDefaultPolicyVersion", "iam:DeletePolicy",
	} {
		if got := statementOf(t, document, edit); got.Effect != effectDeny || got.Resource != boundary {
			t.Fatalf("AC-10 the boundary edit %s is %+v", edit, got)
		}
	}
	for _, statement := range document.Statement {
		if statement.Effect == effectAllow && statement.Resource == boundary {
			t.Fatalf("AC-10 the deployer holds a right on the boundary: %+v", statement)
		}
	}
}

type boundaryDocument struct {
	Statement []struct {
		Effect      string `json:"Effect"`
		Action      any    `json:"Action"`
		NotResource string `json:"NotResource"`
	} `json:"Statement"`
}

func parsedBoundary(t *testing.T, text string) boundaryDocument {
	t.Helper()
	var held boundaryDocument
	if err := json.Unmarshal([]byte(text), &held); err != nil {
		t.Fatalf("the policy %q is not JSON: %v", text, err)
	}
	return held
}

// boundaryCoversBothRoles proves the boundary allows every action the two roles hold and denies IAM outside the
// baori- roles.
func boundaryCoversBothRoles(t *testing.T) {
	t.Helper()
	text, err := driver.BoundaryPolicy(account)
	if err != nil {
		t.Fatal(err)
	}
	allowed := boundaryAllows(t, text)
	held := []string{}
	for _, policy := range driver.RolePolicies(account, region) {
		for _, statement := range parsedBoundary(t, policy).Statement {
			held = append(held, listOf(statement.Action)...)
		}
	}
	for _, action := range held {
		if !slices.Contains(allowed, action) {
			t.Fatalf("AC-10 the boundary does not allow %s, which a baori- role holds", action)
		}
	}
	if _, err := driver.BoundaryPolicy("*"); !errors.Is(err, driver.ErrPolicy) {
		t.Fatalf("AC-10 a boundary outside an account: %v", err)
	}
}

// boundaryAllows gives the actions the boundary allows, failing when it does not deny IAM outside the baori- roles.
func boundaryAllows(t *testing.T, text string) []string {
	t.Helper()
	allowed, deniesIAM := []string{}, false
	for _, statement := range parsedBoundary(t, text).Statement {
		if statement.Effect == effectAllow {
			allowed = append(allowed, listOf(statement.Action)...)
		}
		deniesIAM = deniesIAM || (statement.Effect == effectDeny && statement.NotResource == baoriRoles &&
			slices.Equal(listOf(statement.Action), []string{"iam:*"}))
	}
	if !deniesIAM {
		t.Fatalf("AC-10 the boundary does not deny IAM outside the baori- roles: %s", text)
	}
	return allowed
}

// TestAC11ExistingInstallRefusesThenAttachesTheBoundary deploys on an install made before the boundary: with the old
// grant both the access check and CreateLocation refuse before any change; after the re-grant CreateLocation attaches
// the boundary to both roles, names each in the log and makes no role twice.
func TestAC11ExistingInstallRefusesThenAttachesTheBoundary(t *testing.T) {
	fake := existingInstall(t)
	made, sent, logged := boundaryDriver(t, fake)
	refusedBeforeAnyChange(t, made, sent, fake)
	fake.unbounded = false
	access, err := made.VerifyAccess(t.Context(), drivers.Credentials{Source: source})
	if err != nil || slices.Contains(access.Missing, opIAM(opPutBoundary)) {
		t.Fatalf("AC-11 the access check after the re-grant: %v %v", access.Missing, err)
	}
	if _, err := made.CreateLocation(t.Context(), location); err != nil {
		t.Fatalf("AC-11 CreateLocation after the re-grant: %v", err)
	}
	for _, role := range []string{runtimeRole, schedRole} {
		if fake.boundaries[role] != boundary || !strings.Contains(logged.String(), "role="+role) {
			t.Fatalf("AC-11 %s: boundary %q, log %s", role, fake.boundaries[role], logged)
		}
	}
	rolesKept(t, fake)
}

// refusedBeforeAnyChange proves the access check and CreateLocation refuse under the old grant and change nothing.
func refusedBeforeAnyChange(t *testing.T, made *driver.Driver, sent *recorder, fake *fakeAWS) {
	t.Helper()
	_, accessErr := made.VerifyAccess(t.Context(), drivers.Credentials{Source: source})
	_, locationErr := made.CreateLocation(t.Context(), location)
	if !errors.Is(accessErr, driver.ErrBoundary) || !errors.Is(locationErr, driver.ErrBoundary) {
		t.Fatalf("AC-11 under the old grant: access %v, location %v", accessErr, locationErr)
	}
	if n := changes(sent); n != 0 || len(fake.boundaries) != 0 {
		t.Fatalf("AC-11 the refusal changed %d things, boundaries %v", n, fake.boundaries)
	}
}

func opIAM(operation string) string { return "iam:" + operation }

// rolesKept proves the two roles are the ones made before, never made again.
func rolesKept(t *testing.T, fake *fakeAWS) {
	t.Helper()
	if len(fake.roles) != 2 || fake.roles[runtimeRole][tagOwner] != company {
		t.Fatalf("the roles were made again: %v", fake.roles)
	}
}

// TestAC12BoundaryRefusalNamesWhatWhoAndNextStep reads the refusal: one sentence naming the missing permissions
// boundary and its policy, the cloud account owner who fixes it, and the scoped policy and aws.md section to follow.
func TestAC12BoundaryRefusalNamesWhatWhoAndNextStep(t *testing.T) {
	made, _, _ := boundaryDriver(t, existingInstall(t))
	_, err := made.CreateLocation(t.Context(), location)
	if !errors.Is(err, driver.ErrBoundary) {
		t.Fatalf("AC-12 no refusal: %v", err)
	}
	text := err.Error()
	for _, want := range []string{
		"permissions boundary is missing", boundary, "cloud account owner", "new scoped policy", "docs/drivers/aws.md",
		"run deploy again",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("AC-12 the refusal %q does not name %q", text, want)
		}
	}
	if strings.Contains(text, ". ") || strings.Contains(text, "\u2014") {
		t.Fatalf("AC-12 the refusal %q is not one plain sentence", text)
	}
}

// TestAC13PartialAttachRerunsSafely stops the attach halfway: the error names the role still without the boundary and
// not the one bounded; the rerun attaches only the rest, never attaches twice and makes no role again.
func TestAC13PartialAttachRerunsSafely(t *testing.T) {
	fake := existingInstall(t)
	fake.unbounded = false
	fake.refuseBoundary = schedRole
	made, _, logged := boundaryDriver(t, fake)
	_, err := made.CreateLocation(t.Context(), location)
	if err == nil || !strings.Contains(err.Error(), schedRole) || strings.Contains(err.Error(), runtimeRole) {
		t.Fatalf("AC-13 the halfway error: %v", err)
	}
	if fake.boundaries[runtimeRole] != boundary || fake.boundaries[schedRole] != "" {
		t.Fatalf("AC-13 after the stop: %v", fake.boundaries)
	}
	if _, err := made.CreateLocation(t.Context(), location); err != nil {
		t.Fatalf("AC-13 the rerun: %v", err)
	}
	if fake.boundaries[schedRole] != boundary || fake.calls[opPutBoundary] != 3 ||
		strings.Count(logged.String(), "role="+runtimeRole) != 1 {
		t.Fatalf("AC-13 after the rerun: %v, %d attaches, log %s", fake.boundaries, fake.calls[opPutBoundary], logged)
	}
	rolesKept(t, fake)
}

// TestAC11AdminAndRootAreAcceptedWhileOnlyTheOldScopedGrantIsRefused reads four callers: a principal allowed every
// right on every resource (an administrator) and the root user are accepted as before the boundary and never shown the
// refusal; the scoped grant made before the boundary is refused with the re-grant sentence; the new scoped grant is
// accepted.
func TestAC11AdminAndRootAreAcceptedWhileOnlyTheOldScopedGrantIsRefused(t *testing.T) {
	for _, caller := range []struct {
		name    string
		set     func(*fakeAWS)
		refused bool
	}{
		{name: "administrator", set: func(f *fakeAWS) { f.admin = true; f.granted = map[string]bool{} }},
		{name: "root", set: func(f *fakeAWS) { f.root = true }},
		{name: "old scoped grant", set: func(*fakeAWS) {}, refused: true},
		{name: "new scoped grant", set: func(f *fakeAWS) {
			f.unbounded = false
			for _, action := range driver.Needed() {
				f.granted[action] = true
			}
		}},
	} {
		t.Run(caller.name, func(t *testing.T) {
			fake := existingInstall(t)
			caller.set(fake)
			callerChecked(t, fake, caller.name, caller.refused)
		})
	}
}

// callerChecked runs the access check and CreateLocation for one caller: a refused one gets the re-grant sentence from
// both, an accepted one is never shown it and leaves both roles bounded.
func callerChecked(t *testing.T, fake *fakeAWS, name string, refused bool) {
	t.Helper()
	made, _, _ := boundaryDriver(t, fake)
	access, accessErr := made.VerifyAccess(t.Context(), drivers.Credentials{Source: source})
	_, locationErr := made.CreateLocation(t.Context(), location)
	if refused {
		if !errors.Is(accessErr, driver.ErrBoundary) || !errors.Is(locationErr, driver.ErrBoundary) ||
			!strings.Contains(locationErr.Error(), "grant the new scoped policy") {
			t.Fatalf("AC-11 %s is not refused: access %v, location %v", name, accessErr, locationErr)
		}
		return
	}
	if accessErr != nil || locationErr != nil || len(access.Missing) != 0 {
		t.Fatalf("AC-11 %s is refused: access %v %v, location %v", name, access.Missing, accessErr, locationErr)
	}
	if fake.boundaries[runtimeRole] != boundary || fake.boundaries[schedRole] != boundary {
		t.Fatalf("AC-11 %s left a role without the boundary: %v", name, fake.boundaries)
	}
}

// @obligation AC-30
// TestAC30TheBoundaryLetsAnEnvironmentRoleUseItsQueuesAndRunDatabase attaches staging and production and reads each
// environment role's policy against the boundary: every action it holds is allowed by a boundary statement whose
// resource covers it, the queues only on baori- queues of this account, and the RDS-kept secret only on the
// rds!cluster- secrets of this account tagged with a baori- cluster. The boundary names no environment, so a staging
// role is still held to its own resources by its own policy.
func TestAC30TheBoundaryLetsAnEnvironmentRoleUseItsQueuesAndRunDatabase(t *testing.T) {
	text, err := driver.BoundaryPolicy(account)
	if err != nil {
		t.Fatal(err)
	}
	var held capDocument
	if err := json.Unmarshal([]byte(text), &held); err != nil {
		t.Fatal(err)
	}
	fake := newFakeAWS(t)
	_, refs, err := attachedPair(t, fake, nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, ref := range refs {
		roleWithinBoundary(t, held, name, fake.policies[ref.ID+"-role"])
		if strings.Contains(text, ref.ID) {
			t.Fatalf("AC-30 the boundary names the environment %s", ref.ID)
		}
	}
	environmentUseIsNarrow(t, held)
}

// roleWithinBoundary proves the boundary allows every action an environment role's policy holds on every resource it
// names.
func roleWithinBoundary(t *testing.T, held capDocument, name, text string) {
	t.Helper()
	var policy capDocument
	if err := json.Unmarshal([]byte(text), &policy); err != nil {
		t.Fatal(err)
	}
	for _, statement := range policy.Statement {
		for _, action := range statement.Action {
			for _, resource := range statement.Resource {
				if !held.allows(action, resource) {
					t.Fatalf("AC-30 the boundary does not let %s's role %s on %s", name, action, resource)
				}
			}
		}
	}
}

// capDocument is a policy whose statements hold lists of actions and resources and a condition.
type capDocument struct {
	Statement []struct {
		Sid       string                         `json:"Sid"`
		Effect    string                         `json:"Effect"`
		Action    []string                       `json:"Action"`
		Resource  []string                       `json:"Resource"`
		Condition map[string]map[string][]string `json:"Condition"`
	} `json:"Statement"`
}

// allows says whether an Allow statement names the action and covers the resource, either by a pattern.
func (d capDocument) allows(action, resource string) bool {
	for _, statement := range d.Statement {
		if statement.Effect == effectAllow && slices.ContainsFunc(statement.Action, func(held string) bool {
			return globMatches(held, action)
		}) && slices.ContainsFunc(statement.Resource, func(held string) bool {
			return globMatches(held, resource)
		}) {
			return true
		}
	}
	return false
}

// environmentUseIsNarrow proves the queues sit only on this account's baori- queues and the RDS-kept secret only on
// this account's rds!cluster- secrets tagged with a baori- cluster.
func environmentUseIsNarrow(t *testing.T, held capDocument) {
	t.Helper()
	seen := 0
	for _, statement := range held.Statement {
		switch statement.Sid {
		case "Queues":
			seen++
			if !slices.Equal(statement.Resource, []string{"arn:aws:sqs:*:" + account + ":baori-*"}) {
				t.Fatalf("AC-30 the boundary's queues are %v", statement.Resource)
			}
		case "RunDatabaseSecrets":
			seen++
			tagged := statement.Condition["StringLike"]["secretsmanager:ResourceTag/aws:rds:primaryDBClusterArn"]
			if !slices.Equal(statement.Action, []string{"secretsmanager:GetSecretValue"}) ||
				!slices.Equal(statement.Resource, []string{
					"arn:aws:secretsmanager:*:" + account + ":secret:rds!cluster-*",
				}) || !slices.Equal(tagged, []string{"arn:aws:rds:*:" + account + ":cluster:baori-*"}) {
				t.Fatalf("AC-30 the boundary's RDS secret statement is %+v", statement)
			}
		}
	}
	if seen != 2 {
		t.Fatalf("AC-30 the boundary holds %d of the queue and RDS secret statements, want 2", seen)
	}
}

// globMatches says whether an IAM pattern, where * stands for any run of characters, matches an action or resource.
func globMatches(pattern, value string) bool {
	quoted := strings.ReplaceAll(regexp.QuoteMeta(pattern), `\*`, ".*")
	return regexp.MustCompile("^" + quoted + "$").MatchString(value)
}
