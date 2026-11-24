package driver_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
)

// apiNamed gives the id of the fake's API with the name, or empty.
func apiNamed(fake *fakeAWS, name string) string {
	for id, api := range fake.apis {
		if api["name"] == name {
			return id
		}
	}
	return ""
}

// left lists the running pieces still in the fake: the function and each API.
func left(fake *fakeAWS) []string {
	out := []string{}
	for name := range fake.functions {
		out = append(out, "function "+name)
	}
	for _, api := range fake.apis {
		name, _ := api["name"].(string)
		out = append(out, "api "+name)
	}
	return out
}

func TestRemoveCarriesOnPastARefusedPieceAndNamesEachOne(t *testing.T) {
	fake, h, ref := deployed(t)
	door := apiNamed(fake, ref.ID+"-door")
	fake.answers["DELETE schedule-groups"] = []int{http.StatusForbidden}
	fake.answers["DELETE v2 apis"] = []int{http.StatusForbidden}
	removed, err := h.driver.Remove(context.Background(), ref)
	if !errors.Is(err, driver.ErrNotStopped) {
		t.Fatalf("got %v, want an error matching ErrNotStopped", err)
	}
	for _, named := range []string{"scheduler:schedule-group " + ref.ID, "apigateway:api " + door} {
		if !strings.Contains(err.Error(), named) {
			t.Errorf("the error %q does not name %s", err, named)
		}
	}
	if !strings.Contains(err.Error(), "AccessDeniedException") {
		t.Errorf("the error %q does not carry the refusal", err)
	}
	if got := left(fake); len(got) != 1 || got[0] != "api "+ref.ID+"-door" {
		t.Fatalf("Remove left %v, want only the refused front door", got)
	}
	if len(removed.Stopped) != 2 || len(removed.KeptData) != 3 {
		t.Fatalf("Remove reported stopped %v and kept %v, want the socket and function stopped and three kept",
			removed.Stopped, removed.KeptData)
	}
}

func TestRemoveRunAgainFinishesWhatARefusalLeft(t *testing.T) {
	cases := []struct {
		name, failing string
	}{
		{name: "a refused schedule group delete", failing: "DELETE schedule-groups"},
		{name: "a refused API list", failing: opListAPIs},
		{name: "a refused API delete", failing: "DELETE v2 apis"},
		{name: "a refused function delete", failing: "DELETE 2015-03-31 functions"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake, h, ref := deployed(t)
			fake.answers[tc.failing] = []int{http.StatusForbidden}
			if _, err := h.driver.Remove(context.Background(), ref); !errors.Is(err, driver.ErrNotStopped) {
				t.Fatalf("the first remove gave %v, want an error matching ErrNotStopped", err)
			}
			if _, err := h.driver.Remove(context.Background(), ref); err != nil {
				t.Fatalf("the second remove gave %v, want none", err)
			}
			if got := left(fake); len(got) != 0 {
				t.Fatalf("two removes left %v, want nothing running", got)
			}
		})
	}
}

func TestARefusedKeptDataReadIsReportedAfterEveryPieceIsStopped(t *testing.T) {
	for _, failing := range []string{opDescribeSecret, opDescribeTable} {
		t.Run(failing, func(t *testing.T) {
			fake, h, ref := deployed(t)
			fake.answers[failing] = []int{http.StatusForbidden}
			_, err := h.driver.Remove(context.Background(), ref)
			if err == nil || errors.Is(err, driver.ErrNotStopped) {
				t.Fatalf("got %v, want the refused read and not ErrNotStopped", err)
			}
			if got := left(fake); len(got) != 0 {
				t.Fatalf("Remove left %v, want nothing running", got)
			}
		})
	}
}

func TestRemoveCleansUpAnAttachThatFailedPartWay(t *testing.T) {
	cases := []struct {
		name, failing string
		running, kept int
	}{
		{name: "refused at the WebSocket stage", failing: "POST v2 apis stages", running: 3, kept: 3},
		{name: "refused at the memory key", failing: opCreateSecret, running: 0, kept: 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { removeAfterFailedAttach(t, tc.failing, tc.running, tc.kept) })
	}
}

// removeAfterFailedAttach refuses one attach step, checks what the attach left running, then removes it and checks
// nothing runs, the kept data listed and no data deleted.
func removeAfterFailedAttach(t *testing.T, failing string, running, kept int) {
	t.Helper()
	fake := newFakeAWS(t)
	fake.answers[failing] = []int{http.StatusForbidden}
	h, ref, err := attached(t, fake)
	if err == nil || ref.ID == "" {
		t.Fatalf("the attach gave %+v %v, want its reference with an error", ref, err)
	}
	if got := left(fake); len(got) != running || len(fake.groups) != 0 {
		t.Fatalf("the failed attach left %v and %d groups, want %d running and no group", got, len(fake.groups),
			running)
	}
	removed, err := h.driver.Remove(context.Background(), ref)
	if err != nil {
		t.Fatalf("Remove after a failed attach: %v", err)
	}
	if got := left(fake); len(got) != 0 {
		t.Fatalf("Remove left %v, want nothing running", got)
	}
	if len(removed.KeptData) != kept {
		t.Fatalf("Remove kept %v, want %d pieces listed", removed.KeptData, kept)
	}
	if deleted, n := h.recorder.count(sent.deletion); n != 0 {
		t.Fatalf("Remove deleted %v, want no data deleted", deleted)
	}
}

func TestRemoveFindsTheAPIsOnALaterPage(t *testing.T) {
	fake, h, ref := deployed(t)
	for _, other := range []string{"0-other-1", "0-other-2", "0-other-3"} {
		fake.apis[other] = map[string]any{"apiId": other, "name": other, "protocolType": "HTTP"}
	}
	fake.page = 1
	if _, err := h.driver.Remove(context.Background(), ref); err != nil {
		t.Fatal(err)
	}
	if got := left(fake); len(got) != 3 {
		t.Fatalf("Remove left %v, want only the three other APIs", got)
	}
	if fake.calls[opListAPIs] < 4 {
		t.Fatalf("the APIs were listed %d times, want every page read", fake.calls[opListAPIs])
	}
}

func TestAPieceNotStoppedAndARefusedKeptDataReadAreBothReported(t *testing.T) {
	fake, h, ref := deployed(t)
	fake.answers["DELETE 2015-03-31 functions"] = []int{http.StatusForbidden}
	fake.answers[opDescribeSecret] = []int{http.StatusForbidden}
	_, err := h.driver.Remove(context.Background(), ref)
	if !errors.Is(err, driver.ErrNotStopped) || !strings.Contains(err.Error(), "lambda:function") ||
		strings.Count(err.Error(), "AccessDeniedException") != 2 {
		t.Fatalf("got %v, want the function and the refused secret read both named", err)
	}
}
