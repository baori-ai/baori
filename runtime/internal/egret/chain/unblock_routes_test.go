package chain

import (
	"encoding/json"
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

// inPath is where an OpenAPI parameter sits when it is a path value.
const inPath = "path"

// readUploadRoutes reads every route of a road upload schema of packages/contract, by pattern. Each route's Param
// is the last path value of its path.
func readUploadRoutes(t *testing.T, name string) map[string]Route {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(packageSchemaDir, name)) //nolint:gosec // a fixed schema directory
	failIf(t, err != nil, "reading %s: %v", name, err)
	var doc openAPI
	failIf(t, json.Unmarshal(raw, &doc) != nil, "got %s unreadable", name)
	routes := map[string]Route{}
	for path, methods := range doc.Paths {
		for method, asked := range methods {
			route := asked.route(strings.ToUpper(method) + " " + path)
			routes[route.Pattern] = route
		}
	}
	return routes
}

// route is the route of a pattern as its OpenAPI operation gives it.
func (o openAPIOperation) route(pattern string) Route {
	route := Route{Pattern: pattern, MaxBody: o.RequestBody.MaxBody, Codes: map[int][]string{}}
	for _, parameter := range o.Parameters {
		if parameter.In == inPath {
			route.Param = parameter.Name
		}
	}
	for status, answer := range o.Responses {
		if code, _ := strconv.Atoi(status); len(answer.Refusals) > 0 {
			route.Codes[code] = answer.Refusals
		}
	}
	return route
}

// wantRouteEqual fails unless a Go route has the pattern, path value, body limit and codes by status of its schema.
func wantRouteEqual(t *testing.T, got, want Route) {
	t.Helper()
	failIf(t, got.Pattern != want.Pattern || got.Param != want.Param || got.MaxBody != want.MaxBody,
		"got %s %s %d, want %s %s %d", got.Pattern, got.Param, got.MaxBody, want.Pattern, want.Param, want.MaxBody)
	failIf(t, !maps.EqualFunc(got.Codes, want.Codes, slices.Equal[[]string]), "%s: got codes %v, want %v",
		got.Pattern, got.Codes, want.Codes)
	wantCodesAnswered(t, got)
}

// @obligation AC-04
// TestAC04ConfigAndLocationRoutesEqualTheirOpenAPIRefusals proves the config route and the three location routes carry
// the pattern, path value, body limit and refusal codes by status of config-upload.json and location-upload.json,
// and each code has its own sentence and answers its status.
func TestAC04ConfigAndLocationRoutesEqualTheirOpenAPIRefusals(t *testing.T) {
	config := readUploadRoutes(t, "config-upload.json")
	failIf(t, len(config) != 1, "got %d config routes, want one", len(config))
	wantRouteEqual(t, ConfigRoute(), config[ConfigPattern])
	locations := readUploadRoutes(t, "location-upload.json")
	failIf(t, len(locations) != 3, "got %d location routes, want three", len(locations))
	wantRouteEqual(t, LocationRoute(), locations[LocationPattern])
	wantRouteEqual(t, LocationEnvironmentRoute(), locations[LocationEnvironmentPattern])
	wantRouteEqual(t, LocationDeployRoute(), locations[LocationDeployPattern])
	failIf(t, !strings.Contains(LocationEnvironmentPattern, "{"+LocationParam+"}"), "got %s without {%s}",
		LocationEnvironmentPattern, LocationParam)
	failIf(t, LocationRoute().Refuse(CodeLocationDriverFailed).Status != http.StatusBadGateway,
		"got the driver failure off 502")
}

// @obligation AC-78
// TestAC78TheOperationsRouteEqualsItsOpenAPIRefusals proves the operations route of the gate carries the pattern, path
// value, body limit and refusal codes by status of gate-upload.json, and each code it adds has a sentence of its own.
func TestAC78TheOperationsRouteEqualsItsOpenAPIRefusals(t *testing.T) {
	operations := readUploadRoutes(t, "gate-upload.json")
	failIf(t, len(operations) != 1, "got %d operations routes, want one", len(operations))
	wantRouteEqual(t, LocationOperationsRoute(), operations[LocationOperationsPattern])
	fallback, seen := Sentence("no-such-code"), map[string]bool{}
	for _, code := range OperationCodes() {
		sentence := Sentence(code)
		failIf(t, sentence == fallback || seen[sentence], "got %s with no sentence of its own", code)
		failIf(t, !strings.HasSuffix(sentence, ".") || keyOrPerson.MatchString(sentence), "got %q for %s", sentence,
			code)
		seen[sentence] = true
	}
}

// @obligation AC-04
// TestAC04CompareAndSamplesRoutesAnswerTheViewLinkRefusals proves the compare and samples routes answer exactly the
// refusals view-link.json lists, within its body limit, and each page is a GET beside its POST.
func TestAC04CompareAndSamplesRoutesAnswerTheViewLinkRefusals(t *testing.T) {
	want := readDocumentRoute(t, "view-link.json")
	pages := map[string]Route{ComparePagePattern: CompareRoute(), SamplesPagePattern: SamplesRoute()}
	for page, route := range pages {
		failIf(t, route.MaxBody != want.MaxBody, "%s: got limit %d, want %d", route.Pattern, route.MaxBody,
			want.MaxBody)
		got, all := slices.Sorted(slices.Values(routeCodes(route))), slices.Sorted(slices.Values(want.Refusals))
		failIf(t, !slices.Equal(got, all), "%s: got codes %v, want %v", route.Pattern, got, all)
		_, path, _ := strings.Cut(route.Pattern, " ")
		failIf(t, !strings.HasPrefix(route.Pattern, "POST /_baori/v1/") || page != "GET "+path,
			"got %s and %s, want a GET page beside its POST", page, route.Pattern)
		wantCodesAnswered(t, route)
	}
}

// @obligation AC-04
// TestAC04EveryUnblockCodeHasOnePlainSentence proves each code the change adds is unique, is answered by a new route
// or is the statement audience code, and has its own plain sentence ending with a period that names no key or person
// and is in neither frozen list.
func TestAC04EveryUnblockCodeHasOnePlainSentence(t *testing.T) {
	codes := UnblockCodes()
	failIf(t, len(slices.Compact(slices.Sorted(slices.Values(codes)))) != len(codes), "got a code listed twice")
	failIf(t, len(unblockSentences()) != len(codes), "got %d sentences, want one per code", len(unblockSentences()))
	answered := slices.Concat(routeCodes(ConfigRoute()), routeCodes(LocationRoute()),
		routeCodes(LocationEnvironmentRoute()), []string{CodeStatementAudienceMismatch})
	fallback := Sentence("no-such-code")
	seen := map[string]string{}
	for _, code := range codes {
		sentence := Sentence(code)
		failIf(t, !slices.Contains(answered, code), "got %s answered by no route", code)
		failIf(t, sentence == fallback, "got %s with no sentence", code)
		failIf(t, !strings.HasSuffix(sentence, ".") || strings.Contains(sentence, "\u2014"),
			"got %q for %s, want a plain sentence ending with a period", sentence, code)
		failIf(t, keyOrPerson.MatchString(sentence), "got %q for %s naming a key or person", sentence, code)
		failIf(t, slices.Contains(ServerCodes(), code) || slices.Contains(FR5Codes(), code),
			"got %s in a frozen list too", code)
		failIf(t, seen[sentence] != "", "got %s and %s sharing one sentence", seen[sentence], code)
		seen[sentence] = code
	}
}

// @obligation AC-04
// TestAC04NewRoutePathsAreChecked proves the config and attach routes read their path environment and refuse one
// that is not an environment name before any lookup.
func TestAC04NewRoutePathsAreChecked(t *testing.T) {
	cases := map[string]struct {
		route Route
		want  bool
	}{
		"/_baori/v1/environments/staging/config":          {ConfigRoute(), true},
		"/_baori/v1/environments/Staging/config":          {ConfigRoute(), false},
		"/_baori/v1/locations/eu-one/environments/prod":   {LocationEnvironmentRoute(), true},
		"/_baori/v1/locations/eu-one/environments/-prod":  {LocationEnvironmentRoute(), false},
		"/_baori/v1/locations/eu-one/environments/a.prod": {LocationEnvironmentRoute(), false},
	}
	for path, c := range cases {
		mux := http.NewServeMux()
		got := false
		mux.HandleFunc(c.route.Pattern, func(_ http.ResponseWriter, r *http.Request) {
			_, got = c.route.Environment(r)
		})
		mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodPut, path, nil))
		failIf(t, got != c.want, "got %v for %s, want %v", got, path, c.want)
	}
}
