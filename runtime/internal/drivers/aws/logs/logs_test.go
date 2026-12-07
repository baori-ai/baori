package logs_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/logs"
)

// fakeLogs answers CreateLogGroup and PutRetentionPolicy as CloudWatch Logs does: a group made twice is refused with
// ResourceAlreadyExistsException, and a new group keeps no retention until one is put.
type fakeLogs struct {
	mu        sync.Mutex
	groups    map[string]int
	tags      map[string]map[string]string
	calls     []string
	versioned []string
}

func (f *fakeLogs) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Group string            `json:"logGroupName"`
		Days  int               `json:"retentionInDays"`
		Tags  map[string]string `json:"tags"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	f.mu.Lock()
	defer f.mu.Unlock()
	operation := strings.TrimPrefix(r.Header.Get("X-Amz-Target"), "Logs_20140328.")
	f.calls = append(f.calls, operation)
	f.versioned = append(f.versioned, r.Header.Get("Content-Type"))
	switch operation {
	case "CreateLogGroup":
		if _, there := f.groups[in.Group]; there {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"__type":"ResourceAlreadyExistsException"}`))
			return
		}
		f.groups[in.Group], f.tags[in.Group] = 0, in.Tags
	case "PutRetentionPolicy":
		f.groups[in.Group] = in.Days
	}
	_, _ = w.Write([]byte(`{}`))
}

func newLogs(t *testing.T) (*fakeLogs, logs.Client) {
	t.Helper()
	fake := &fakeLogs{groups: map[string]int{}, tags: map[string]map[string]string{}}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	return fake, logs.Client{Call: &call.Client{
		Settings: aws.Settings{Region: "eu-west-1", Endpoint: server.URL}, Host: logs.Service, Service: logs.Service,
		Credentials: func(string) string { return "x" },
	}}
}

// @obligation AC-37
// TestAC37LogGroupsGetSevenDaysInStagingAndThirtyInProductionBeforeAnyRun proves an environment with no setting gets
// 7 days in staging and 30 in production, set on the group as it is made, through the JSON 1.1 protocol.
func TestAC37LogGroupsGetSevenDaysInStagingAndThirtyInProductionBeforeAnyRun(t *testing.T) {
	fake, client := newLogs(t)
	for _, tc := range []struct {
		group      string
		production bool
		want       int
	}{{"/aws/lambda/baori-acme-staging-1", false, 7}, {"/aws/lambda/baori-acme-production-2", true, 30}} {
		days, err := logs.Retention("", tc.production)
		if err != nil || days != tc.want {
			t.Fatalf("AC-37 the default retention is %d (%v), want %d", days, err, tc.want)
		}
		if err := client.Ensure(t.Context(), tc.group, days, map[string]string{"baori:managed": "true"}); err != nil {
			t.Fatalf("AC-37 making %s: %v", tc.group, err)
		}
		if fake.groups[tc.group] != tc.want || fake.tags[tc.group]["baori:managed"] != "true" {
			t.Fatalf("AC-37 %s holds %d days and tags %v", tc.group, fake.groups[tc.group], fake.tags[tc.group])
		}
	}
	if strings.Join(fake.calls, ",") != "CreateLogGroup,PutRetentionPolicy,CreateLogGroup,PutRetentionPolicy" ||
		fake.versioned[0] != "application/x-amz-json-1.1" {
		t.Fatalf("AC-37 the calls were %v as %v", fake.calls, fake.versioned)
	}
	if logs.FunctionGroup("baori-acme-staging-1") != "/aws/lambda/baori-acme-staging-1" {
		t.Fatal("AC-37 the function's group is not the one Lambda writes to")
	}
}

// @obligation AC-37
// TestAC37ASetRetentionFromTheAllowedListIsUsedAndAnyOtherIsRefused proves a set value from the AWS list replaces
// the default and a value outside it is refused before any call.
//
//nolint:gocyclo // one scenario, read top to bottom
func TestAC37ASetRetentionFromTheAllowedListIsUsedAndAnyOtherIsRefused(t *testing.T) {
	fake, client := newLogs(t)
	for _, allowed := range logs.Allowed() {
		days, err := logs.Retention(strconv.Itoa(allowed), false)
		if err != nil || days != allowed {
			t.Fatalf("AC-37 the allowed %d gave %d (%v)", allowed, days, err)
		}
	}
	if len(logs.Allowed()) != 22 || logs.Allowed()[0] != 1 || logs.Allowed()[21] != 3653 {
		t.Fatalf("AC-37 the allowed list is %v", logs.Allowed())
	}
	for _, refused := range []string{"2", "31", "0", "-7", "ten", "3654"} {
		if _, err := logs.Retention(refused, true); !errors.Is(err, logs.ErrRetention) {
			t.Fatalf("AC-37 the retention %q was accepted: %v", refused, err)
		}
	}
	if err := client.Ensure(t.Context(), "/aws/lambda/baori-x", 31, nil); !errors.Is(err, logs.ErrRetention) ||
		len(fake.calls) != 0 {
		t.Fatalf("AC-37 a refused retention reached AWS: %v after %v", err, fake.calls)
	}
	err := client.Ensure(t.Context(), "/aws/lambda/baori-x", 90, nil)
	if err != nil || fake.groups["/aws/lambda/baori-x"] != 90 {
		t.Fatalf("AC-37 the set 90 days gave %d (%v)", fake.groups["/aws/lambda/baori-x"], err)
	}
}

// @obligation AC-37
// TestAC37AGroupAlreadyThereStillGetsItsRetention proves a re-run, or a group Lambda made with no retention, makes no
// second group and has its retention put again.
func TestAC37AGroupAlreadyThereStillGetsItsRetention(t *testing.T) {
	fake, client := newLogs(t)
	fake.groups["/aws/lambda/baori-y"] = 0
	for range 2 {
		if err := client.Ensure(t.Context(), "/aws/lambda/baori-y", 7, nil); err != nil {
			t.Fatalf("AC-37 a group already there failed: %v", err)
		}
	}
	if fake.groups["/aws/lambda/baori-y"] != 7 || len(fake.groups) != 1 {
		t.Fatalf("AC-37 the groups are %v", fake.groups)
	}
}
