package chain

import (
	"encoding/json"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// packageSchemaDir holds the contract schemas that have no runtime copy, such as the road upload routes.
const packageSchemaDir = "../../../../packages/contract/schema"

// readPackageRoute reads a road upload schema of packages/contract into the Route it describes, as schemaRoute does
// for the runtime copies.
func readPackageRoute(t *testing.T, name string) Route {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(packageSchemaDir, name)) //nolint:gosec // a fixed schema directory
	failIf(t, err != nil, "reading %s: %v", name, err)
	var doc openAPI
	if err := json.Unmarshal(raw, &doc); err != nil || len(doc.Paths) != 1 {
		t.Fatalf("got %s unreadable or without one path: %v", name, err)
	}
	route := Route{Codes: map[int][]string{}}
	for path, methods := range doc.Paths {
		put := methods["put"]
		route.Pattern, route.MaxBody = "PUT "+path, put.RequestBody.MaxBody
		for _, parameter := range put.Parameters {
			if parameter.In == "path" {
				route.Param = parameter.Name
			}
		}
		for status, answer := range put.Responses {
			if code, _ := strconv.Atoi(status); len(answer.Refusals) > 0 {
				route.Codes[code] = answer.Refusals
			}
		}
	}
	return route
}

// documentRoute is a document schema carrying its route in x-baori-route, its body limit and its refusals.
type documentRoute struct {
	Route    string   `json:"x-baori-route"`
	MaxBody  int64    `json:"x-baori-max-body-bytes"`
	Refusals []string `json:"x-baori-refusals"`
}

func readDocumentRoute(t *testing.T, name string) documentRoute {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(packageSchemaDir, name)) //nolint:gosec // a fixed schema directory
	failIf(t, err != nil, "reading %s: %v", name, err)
	var doc documentRoute
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("reading %s: %v", name, err)
	}
	return doc
}

// @obligation UE-07
// TestUE07RoadRoutesEqualTheSchemas proves the desired, trusted root and people routes have the pattern, path value,
// body limit and refusal codes by status of their upload schemas, and the rollback and viewing link routes the route,
// body limit and refusal codes their document schemas carry.
func TestUE07RoadRoutesEqualTheSchemas(t *testing.T) {
	cases := map[string]Route{
		"desired-upload.json": DesiredRoute(), "trusted-root-upload.json": TrustedRootRoute(),
		"people-upload.json": PeopleRoute(),
	}
	for name, route := range cases {
		t.Run(name, func(t *testing.T) {
			want := readPackageRoute(t, name)
			failIf(t, route.Pattern != want.Pattern || route.Param != want.Param || route.MaxBody != want.MaxBody,
				"got %s %s %d, want %s %s %d", route.Pattern, route.Param, route.MaxBody, want.Pattern,
				want.Param, want.MaxBody)
			failIf(t, !maps.EqualFunc(route.Codes, want.Codes, slices.Equal[[]string]), "got codes %v, want %v",
				route.Codes, want.Codes)
		})
	}
	documents := map[string]Route{"rollback-request.json": RollbackRoute(), "view-link.json": ViewRoute()}
	for name, route := range documents {
		t.Run(name, func(t *testing.T) {
			want := readDocumentRoute(t, name)
			failIf(t, route.Pattern != want.Route || route.MaxBody != want.MaxBody, "got %s %d, want %s %d",
				route.Pattern, route.MaxBody, want.Route, want.MaxBody)
			got, all := slices.Sorted(slices.Values(routeCodes(route))), slices.Sorted(slices.Values(want.Refusals))
			failIf(t, !slices.Equal(got, all), "got codes %v, want %v", got, all)
		})
	}
}

// @obligation UE-07
// TestUE07EveryRouteIsFrozen proves each route func carries its frozen pattern, path value and body limit, every
// refusal code it lists is a code with its own sentence, and Refuse answers each code with the status it is listed
// under.
func TestUE07EveryRouteIsFrozen(t *testing.T) {
	cases := []struct {
		route   Route
		pattern string
		param   string
		body    int64
	}{
		{DesiredRoute(), DesiredPattern, paramEnvironment, DesiredMaxBody},
		{TrustedRootRoute(), TrustedRootPattern, paramDigest, RootMaxBody},
		{PeopleRoute(), PeoplePattern, paramDigest, PeopleMaxBody},
		{RollbackRoute(), RollbackPattern, paramEnvironment, RollbackMaxBody},
		{ApprovedRoute(), ApprovedPattern, paramEnvironment, 0},
		{FixItRoute(), FixItPattern, paramEnvironment, 0},
		{GoLiveRoute(), GoLivePattern, "release_digest", PageMaxBody},
		{WideningRoute(), WideningPattern, paramDigest, PageMaxBody},
		{PasskeyEnrolRoute(), PasskeyEnrolPattern, "", PageMaxBody},
		{ChallengeRoute(), ChallengePattern, "", PageMaxBody},
		{ViewRoute(), ViewPattern, "", PageMaxBody},
	}
	for _, c := range cases {
		failIf(t, c.route.Pattern != c.pattern, "got %s, want %s", c.route.Pattern, c.pattern)
		failIf(t, c.route.Param != c.param, "%s: got path value %q, want %q", c.pattern, c.route.Param, c.param)
		failIf(t, c.route.MaxBody != c.body, "%s: got limit %d, want %d", c.pattern, c.route.MaxBody, c.body)
		wantCodesAnswered(t, c.route)
	}
	failIf(t, ViewLinkHeader != "Baori-View-Link", "got header %s, want Baori-View-Link", ViewLinkHeader)
	const get, post = "GET ", "POST "
	pages := map[string]string{
		WideningShowPattern: post, GoLivePagePattern: get,
		WideningPagePattern: get, PasskeyEnrolPage: get, ViewPagePattern: get,
	}
	for pattern, method := range pages {
		failIf(t, !strings.HasPrefix(pattern, method+"/_baori/v1/"), "got %s, want a %s page", pattern, method)
	}
}

// wantCodesAnswered fails unless every code a route lists has its own sentence and Refuse answers it with the status
// it is listed under.
func wantCodesAnswered(t *testing.T, route Route) {
	t.Helper()
	fallback := Sentence("no-such-code")
	for status, codes := range route.Codes {
		for _, code := range codes {
			failIf(t, Sentence(code) == fallback, "%s answers %s with no sentence", route.Pattern, code)
			got := route.Refuse(code)
			failIf(t, got.Status != status || got.Code != code, "%s: got %+v for %s, want status %d", route.Pattern,
				got, code, status)
		}
	}
}

// @obligation UE-07
// TestUE07RoadCodesAreFrozen proves the road codes are the frozen FR-11 list, each is a server code with its own
// sentence, and the plan limit sentence carries the plan's own number.
func TestUE07RoadCodesAreFrozen(t *testing.T) {
	want := frozenServerCodes()[len(frozenServerCodes())-len(RoadCodes()):]
	if got := RoadCodes(); !slices.Equal(got, want) || len(got) != 31 {
		t.Fatalf("got road codes %v, want %v", got, want)
	}
	if got := PlanLimitSentence(3); got != "Your plan allows 3 environments. Remove one or upgrade." {
		t.Fatalf("got %q, want the frozen sentence with the plan's number", got)
	}
	if got := PlanLimitSentence(7); !strings.Contains(got, " 7 ") {
		t.Fatalf("got %q, want the number from the plan", got)
	}
}

// @obligation UE-07
// TestUE07EnvironmentPathIsChecked proves a route reads its path environment and refuses one that is not an
// environment name before any lookup.
func TestUE07EnvironmentPathIsChecked(t *testing.T) {
	route := DesiredRoute()
	for path, want := range map[string]bool{
		"/_baori/v1/environments/staging/desired":                         true,
		"/_baori/v1/environments/Staging/desired":                         false,
		"/_baori/v1/environments/-staging/desired":                        false,
		"/_baori/v1/environments/a.b/desired":                             false,
		"/_baori/v1/environments/staging-two/desired":                     true,
		"/_baori/v1/environments/" + strings.Repeat("a", 65) + "/desired": false,
	} {
		mux := http.NewServeMux()
		got := false
		mux.HandleFunc(route.Pattern, func(_ http.ResponseWriter, r *http.Request) {
			_, got = route.Environment(r)
		})
		mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodPut, path, nil))
		failIf(t, got != want, "got %v for %s, want %v", got, path, want)
	}
}

// failIf fails the test with the message when bad is true.
func failIf(t *testing.T, bad bool, format string, args ...any) {
	t.Helper()
	if bad {
		t.Fatalf(format, args...)
	}
}

// retiredWords are the names of the "changed by the AI" mark and its diff (EF-08). None may come back in the server
// code of runtime/internal/egret, its page scripts or its stylesheet.
func retiredWords() []string {
	return []string{
		"aimark", "data-ai-mark", "MarkSentence", "GoLiveChanges", "DiffSource", "PurposeChanges", "ai_mark",
		"ReleasesByAI", "releases_by_ai", "AIDiff", "Changes by the AI", ".diff {", "'changes'",
		"/changes",
	}
}

// @obligation EF-08
// @obligation AC-9
// TestEF08TheAIMarkAndDiffStayGone proves the route table has no changes route, and no server file of
// runtime/internal/egret (Go, page script, template or stylesheet, tests aside) names the AI mark, the diff or the
// changes purpose.
func TestEF08TheAIMarkAndDiffStayGone(t *testing.T) {
	routes, err := os.ReadFile("routes.go")
	failIf(t, err != nil || strings.Contains(string(routes), "/changes"), "got a changes route in the table: %v", err)
	checked := 0
	err = filepath.WalkDir("..", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || strings.HasSuffix(name, "_test.go") {
			return err
		}
		switch filepath.Ext(name) {
		case ".go", ".js", ".css", ".html":
		default:
			return nil
		}
		raw, err := os.ReadFile(name) //nolint:gosec // a file of this module
		if err != nil {
			return err
		}
		checked++
		for _, word := range retiredWords() {
			failIf(t, strings.Contains(string(raw), word), "%s names %q, want the AI mark and diff gone", name, word)
		}
		return nil
	})
	failIf(t, err != nil || checked < 50, "walked %d files: %v", checked, err)
	_, err = os.Stat("../aimark")
	failIf(t, err == nil, "got the aimark package back")
}
