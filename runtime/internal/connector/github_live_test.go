package connector_test

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/connector/vendorwire"
	"github.com/baori-ai/baori/runtime/internal/memory"
)

const gitHubSearch = `{"total_count":1,"incomplete_results":false,"items":[` + issueJSON + `]}`

func TestAC17EachReadCarriesTheBearerTheAPIVersionTheMediaTypeAndAUserAgentToItsPath(t *testing.T) {
	g := newGitHub(t)
	g.api.Script(vendortest.Answer{Body: issueJSON}, vendortest.Answer{Body: `{"number":12,"title":"Fix","state":"open"}`})
	if _, err := g.call(ghGetIssue, issueAt(gitHubRepo, 7)); err != nil {
		t.Fatal(err)
	}
	pull := map[string]any{ghOwner: gitHubOwner, ghRepo: "gadgets", "pull_number": float64(12)}
	if _, err := g.call("get-pull-request", pull); err != nil {
		t.Fatal(err)
	}
	want := []string{"/repos/octo-example/widgets/issues/7", "/repos/octo-example/gadgets/pulls/12"}
	for at, seen := range g.api.Seen() {
		sent := []string{
			seen.Method, seen.Host, seen.Path, seen.Header.Get("Authorization"),
			seen.Header.Get("X-GitHub-Api-Version"), seen.Header.Get("Accept"), seen.Header.Get("User-Agent"),
		}
		if !slices.Equal(sent, []string{
			http.MethodGet, gitHubAPI, want[at], "Bearer " + g.access, gitHubVersion,
			"application/vnd.github+json", "baori-guard",
		}) {
			t.Errorf("read %d sent %v", at, sent)
		}
	}
}

func TestAC17SearchSendsTheComposedQueryWithARepoTermPerListedRepositoryAndAnIsQualifier(t *testing.T) {
	g := newGitHub(t)
	g.api.Script(vendortest.Answer{Body: gitHubSearch})
	input := map[string]any{ghType: "pull-request", "state": "open", "label": "bug", ghWords: "checkout button"}
	if _, err := g.call("search-issues", input); err != nil {
		t.Fatal(err)
	}
	seen := g.api.Seen()[0]
	asked, _ := url.ParseQuery(seen.Query)
	q := "repo:octo-example/gadgets repo:octo-example/widgets label:bug state:open is:pull-request checkout button"
	if seen.Path != "/search/issues" || asked.Get("q") != q || asked.Get("per_page") != "10" {
		t.Fatalf("search sent %s?%s", seen.Path, seen.Query)
	}
	g.api.Script(vendortest.Answer{Body: gitHubSearch})
	if _, err := g.call("search-issues", map[string]any{ghType: "issue"}); err != nil {
		t.Fatal(err)
	}
	empty, _ := url.ParseQuery(g.api.Seen()[1].Query)
	if empty.Get("q") != "repo:octo-example/gadgets repo:octo-example/widgets is:issue" {
		t.Fatalf("a search with no filters asked %q", empty.Get("q"))
	}
}

func TestAC17AQueryWordARepositoryOutsideTheListOrAMissingQualifierIsRefusedBeforeAnyRequest(t *testing.T) {
	g := newGitHub(t)
	refused := []struct {
		grant string
		input map[string]any
	}{
		{ghGetIssue, issueAt("secrets", 7)},
		{ghGetIssue, map[string]any{ghOwner: "other-example", ghRepo: gitHubRepo, ghIssue: float64(7)}},
		{ghGetIssue, map[string]any{ghOwner: gitHubOwner, ghRepo: gitHubRepo, ghIssue: "7"}},
		{"add-comment", map[string]any{ghOwner: gitHubOwner, ghRepo: "..", ghIssue: float64(7), "body": "x"}},
		{"search-issues", map[string]any{ghType: "issue", ghWords: "repo:other-example/secrets"}},
		{"search-issues", map[string]any{ghWords: "checkout"}},
	}
	for _, call := range refused {
		if _, err := g.call(call.grant, call.input); err == nil {
			t.Errorf("%s with %v was sent", call.grant, call.input)
		}
	}
	if len(g.api.Seen()) != 0 {
		t.Fatalf("the fixture saw %d requests", len(g.api.Seen()))
	}
}

func TestAC17AReadIsCheckedAgainstTheListedPairsAndNotEachPartAlone(t *testing.T) {
	g := newGitHub(t)
	tool, _ := g.executor.Tools.Find(gitHubName + "/get-issue")
	tool.Request.Allowed.Values = []string{"octo-example/widgets", "other-example/gadgets"}
	pair := map[string]any{ghOwner: gitHubOwner, ghRepo: "gadgets", ghIssue: float64(7)}
	err := vendorwire.Allowed(tool.Request.Allowed, pair)
	if !errors.Is(err, vendorwire.ErrNotListed) || vendorwire.Allowed(tool.Request.Allowed, issueAt("WIDGETS", 7)) != nil {
		t.Fatalf("a crossed pair gave %v", err)
	}
}

func TestAC17ARedirectToAnotherHostIsRefusedAndNotFollowed(t *testing.T) {
	g := newGitHub(t)
	g.api.Script(vendortest.Answer{Status: http.StatusMovedPermanently, Location: "https://evil.example/repos/x"})
	if _, err := g.call(ghGetIssue, issueAt(gitHubRepo, 7)); err == nil {
		t.Fatal("a redirect was followed")
	}
	if len(g.api.Seen()) != 1 || slices.ContainsFunc(g.api.Dialed(), func(at string) bool {
		return strings.Contains(at, "evil")
	}) {
		t.Fatalf("the guard reached %v", g.api.Dialed())
	}
}

func limited(status int, header map[string]string) vendortest.Answer {
	header["X-GitHub-Request-Id"] = "0A1B:2C3D:4E5F"
	body := `{"message":"You have exceeded a secondary rate limit."}`
	return vendortest.Answer{Status: status, Header: header, Body: body}
}

func TestAC23AReadWaitsAsGitHubStatesBeforeItsRetryAndAWriteIsNotRetried(t *testing.T) {
	g := newGitHub(t)
	reset := strconv.FormatInt(g.now.Add(90*time.Second).Unix(), 10)
	g.api.Script(limited(http.StatusForbidden, map[string]string{retryHeader: "30"}),
		limited(http.StatusTooManyRequests, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": reset}),
		vendortest.Answer{Body: issueJSON})
	if _, err := g.call(ghGetIssue, issueAt(gitHubRepo, 7)); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(g.waits, []time.Duration{30 * time.Second, 60 * time.Second}) {
		t.Fatalf("the read waited %v", g.waits)
	}
	floor := newGitHub(t)
	floor.api.Script(limited(http.StatusForbidden, map[string]string{}), vendortest.Answer{Body: issueJSON})
	if _, err := floor.call(ghGetIssue, issueAt(gitHubRepo, 7)); err != nil || !slices.Equal(floor.waits,
		[]time.Duration{vendorwire.GitHubFloor}) {
		t.Fatalf("a limit stating neither waited %v: %v", floor.waits, err)
	}
	write := newGitHub(t)
	write.api.Script(limited(http.StatusTooManyRequests, map[string]string{retryHeader: "1"}))
	comment := map[string]any{ghOwner: gitHubOwner, ghRepo: gitHubRepo, ghIssue: float64(7), "body": "Thanks"}
	if _, err := write.call("add-comment", comment); err == nil || len(write.waits) != 0 || len(write.api.Seen()) != 1 {
		t.Fatalf("a limited write gave %v after %v waits and %d requests", err, write.waits, len(write.api.Seen()))
	}
}

func TestAC23APlain403FromGitHubIsARefusalAndIsNotRetried(t *testing.T) {
	g := newGitHub(t)
	g.api.Script(vendortest.Answer{Status: http.StatusForbidden, Header: map[string]string{
		"X-GitHub-Request-Id": "0A1B:2C3D:4E5F",
	}, Body: `{"message":"Resource not accessible by integration"}`})
	if _, err := g.call(ghGetIssue, issueAt(gitHubRepo, 7)); err == nil || len(g.waits) != 0 {
		t.Fatalf("a refusal gave %v after %v waits", err, g.waits)
	}
}

func TestAC22WithdrawingTheConnectionDeletesItsGrantOnceAndTheStoredTokenIsGone(t *testing.T) {
	g := newGitHub(t)
	done, err := g.tokens.Withdraw(context.Background(), gitHubName, memory.DefaultTenant, gitHubPerson, "owner")
	if err != nil || done.Revoke != wsRevoked || !slices.Equal(g.oauth.Revoked(), []string{g.access}) {
		t.Fatalf("the withdrawal gave %+v %v, revoked %d tokens", done, err, len(g.oauth.Revoked()))
	}
	want := "DELETE /applications/" + gitHubID + "/grant application/json " + gitHubID
	if got := g.oauth.Reached(); got[len(got)-1] != want {
		t.Fatalf("the revoke reached %v", got)
	}
	if left := g.tokens.Secrets(gitHubName, memory.DefaultTenant, gitHubPerson); len(left) != 0 {
		t.Fatalf("the token was kept: %d secrets", len(left))
	}
}

func TestAC24NoClientSecretOrTokenReachesALogAnEventOrAnError(t *testing.T) {
	g := newGitHub(t)
	g.api.Script(vendortest.Answer{Status: http.StatusBadRequest, Reflect: true})
	_, err := g.call(ghGetIssue, issueAt(gitHubRepo, 7))
	if err == nil {
		t.Fatal("a refused read passed")
	}
	_, _ = g.tokens.Withdraw(context.Background(), gitHubName, memory.DefaultTenant, gitHubPerson, "owner")
	text := err.Error() + g.logs.String()
	for _, event := range g.events {
		text += event.Kind + event.Reason
	}
	for _, kept := range []string{hubSpotSecret, g.access, g.oauth.Canary + "-refresh"} {
		if strings.Contains(text, kept) {
			t.Errorf("a secret reached the errors, logs or events: %q", kept)
		}
	}
}
