package driver_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
)

func TestARefusedStepFailsTheAttach(t *testing.T) {
	for _, failing := range []string{
		"PUT bucket ", "CreateTable", "CreateSecret", "POST 2015-03-31 functions",
		opListAPIs, "POST schedule-groups", opRoleTags, "PutRolePolicy",
	} {
		fake := newFakeAWS(t)
		fake.answers[failing] = []int{http.StatusForbidden}
		if _, _, err := attached(t, fake); err == nil {
			t.Fatalf("a refused %s went unnoticed", failing)
		}
	}
	fake := newFakeAWS(t)
	fake.answers[opListAPIs] = []int{http.StatusOK, http.StatusForbidden}
	if _, _, err := attached(t, fake); err == nil {
		t.Fatal("a refused WebSocket API went unnoticed")
	}
	fake = newFakeAWS(t)
	fake.answers["PutRolePolicy"] = []int{http.StatusOK, http.StatusForbidden}
	if _, _, err := attached(t, fake); err == nil {
		t.Fatal("a refused scheduler role went unnoticed")
	}
}

func TestAMemoryKeyThatCannotBeMadeFailsTheAttach(t *testing.T) {
	fake := newFakeAWS(t)
	made, _ := driver.New(driver.Config{
		Env: env(fake.url), Credentials: drivers.Credentials{Source: source},
		MemoryKey: func() (string, error) { return "", errors.New("no randomness") },
	})
	location, err := made.CreateLocation(context.Background(), drivers.Location{Account: account, Region: region})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := made.AttachEnvironment(context.Background(), location, drivers.Environment{Name: "p"}); err == nil {
		t.Fatal("an attach with no memory key succeeded")
	}
}

func TestRemoveRefusesWhilePinnedAndReportsARefusedStep(t *testing.T) {
	fake, h, ref := deployed(t)
	ctx := context.Background()
	h.pinned[drivertest.Digest(1)] = true
	if _, err := h.driver.Remove(ctx, ref); !errors.Is(err, drivers.ErrPinned) {
		t.Fatalf("a remove under a pinned version gave %v", err)
	}
	h.pinned[drivertest.Digest(1)] = false
	for _, failing := range []string{
		"DELETE schedule-groups", opListAPIs, "DELETE v2 apis",
		"DELETE 2015-03-31 functions", opDescribeSecret, opDescribeTable,
	} {
		fake.answers[failing] = []int{http.StatusForbidden}
		if _, err := h.driver.Remove(ctx, ref); err == nil {
			t.Fatalf("a refused %s went unnoticed", failing)
		}
	}
	failing := newHarness(t, fake.url, h.trusted, nil)
	failing.driver = mustPinErr(t, fake.url)
	if _, err := failing.driver.Remove(ctx, ref); err == nil {
		t.Fatal("a pin store that cannot be read let the remove through")
	}
	if _, err := failing.driver.Rollback(ctx, ref); err == nil {
		t.Fatal("a pin store that cannot be read let the rollback through")
	}
}

func mustPinErr(t *testing.T, url string) *driver.Driver {
	t.Helper()
	made, err := driver.New(driver.Config{
		Env: env(url), Credentials: drivers.Credentials{Source: source},
		Pinned: func(context.Context, drivers.EnvironmentRef) ([]string, error) {
			return nil, errors.New("the run database is asleep")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return made
}

func TestReadsReportAFailedFunctionAndRefusedCalls(t *testing.T) {
	fake, h, ref := deployed(t)
	ctx := context.Background()
	fake.answers["GET 2019-09-30 functions concurrency"] = []int{http.StatusForbidden}
	if _, err := h.driver.Metrics(ctx, ref); err == nil {
		t.Fatal("a refused lanes read went unnoticed")
	}
	fake.answers["GET 2015-03-31 functions versions"] = []int{http.StatusForbidden, http.StatusForbidden}
	if _, err := h.driver.Current(ctx, ref); err == nil {
		t.Fatal("a refused versions read went unnoticed")
	}
	if _, err := h.driver.Rollback(ctx, ref); err == nil {
		t.Fatal("a refused versions read let the rollback through")
	}
	fake.answers["GET 2015-03-31 functions aliases"] = []int{http.StatusForbidden}
	if _, err := h.driver.Rollback(ctx, ref); err == nil {
		t.Fatal("a refused alias read let the rollback through")
	}
	fake.functions[ref.ID].alias = "99"
	if current, err := h.driver.Current(ctx, ref); err != nil || current != "" {
		t.Fatalf("an alias on an unknown version reads %q %v", current, err)
	}
	fake.functions[ref.ID].config["State"] = "Failed"
	fake.answers["GetResources"] = []int{http.StatusForbidden}
	if _, err := h.driver.Inventory(ctx, ref.Location); err == nil {
		t.Fatal("a refused inventory went unnoticed")
	}
	if driver.KindOf("not-an-arn") != "unknown" || driver.KindOf("arn:aws:s3:::bucket") != "s3" {
		t.Fatal("the kinds of short ARNs are wrong")
	}
}
