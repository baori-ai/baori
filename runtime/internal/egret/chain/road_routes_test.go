package chain

import (
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// routePatternsIn reads every string constant of a Go file whose value is an HTTP method and a /_baori/v1 path.
func routePatternsIn(t *testing.T, name string) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
	failIf(t, err != nil, "parsing %s: %v", name, err)
	var patterns []string
	ast.Inspect(file, func(node ast.Node) bool {
		literal, ok := node.(*ast.BasicLit)
		if !ok || literal.Kind != token.STRING {
			return true
		}
		value, err := strconv.Unquote(literal.Value)
		if err == nil {
			if _, path, found := strings.Cut(value, " "); found && strings.HasPrefix(path, "/_baori/v1/") {
				patterns = append(patterns, value)
			}
		}
		return true
	})
	return patterns
}

// @obligation AC-38 EF-02
// TestAC38EF02EveryPatternOnceAcrossBothRouteFiles proves every route pattern written in routes.go and
// road_routes.go appears exactly once across the two files, and the pull and run log patterns are among them.
func TestAC38EF02EveryPatternOnceAcrossBothRouteFiles(t *testing.T) {
	all := slices.Concat(routePatternsIn(t, "routes.go"), routePatternsIn(t, "road_routes.go"))
	seen := map[string]bool{}
	for _, pattern := range all {
		failIf(t, seen[pattern], "got %s written twice across routes.go and road_routes.go", pattern)
		seen[pattern] = true
	}
	failIf(t, !seen[PullPattern] || !seen[RunLogPattern], "got %v, want the pull and run log patterns", all)
}

// @obligation AC-38 EF-02
// TestAC38EF02PullAndRunLogRoutesAreFrozen proves the pull and run log routes carry their pattern, path value and
// body limit, each code they list has its own sentence and answers its status, and the path environment of the run
// log read is checked.
func TestAC38EF02PullAndRunLogRoutesAreFrozen(t *testing.T) {
	cases := []struct {
		route   Route
		pattern string
		param   string
		body    int64
	}{
		{PullRoute(), "PUT /_baori/v1/releases/{digest}/pull", paramDigest, 64 << 10},
		{RunLogRoute(), "POST /_baori/v1/environments/{environment}/run-log", paramEnvironment, 64 << 10},
	}
	for _, c := range cases {
		failIf(t, c.route.Pattern != c.pattern, "got %s, want %s", c.route.Pattern, c.pattern)
		failIf(t, c.route.Param != c.param, "%s: got path value %q, want %q", c.pattern, c.route.Param, c.param)
		failIf(t, c.route.MaxBody != c.body, "%s: got limit %d, want %d", c.pattern, c.route.MaxBody, c.body)
		wantCodesAnswered(t, c.route)
	}
	failIf(t, PullRoute().Refuse(CodePullServingRelease).Status != http.StatusConflict, "got pull-serving-release not 409")
	failIf(t, RunLogRoute().Refuse(CodeRunLogNotAllowed).Status != http.StatusForbidden, "got run-log-not-allowed not 403")
	for _, code := range RollbackPinnedCodes() {
		failIf(t, Sentence(code) == Sentence("no-such-code"), "got %s with no sentence", code)
	}
}

// @obligation AC-38 EF-02
// TestAC38EF02PolicyUploadRouteAddsTheFirstPolicyCodes proves the policy handler's route keeps every code of the
// policy-upload.json route and adds the first policy codes under 403 and 409, each with its sentence.
func TestAC38EF02PolicyUploadRouteAddsTheFirstPolicyCodes(t *testing.T) {
	route, plain := PolicyUploadRoute(), PolicyRoute()
	failIf(t, route.Pattern != PolicyPattern || route.MaxBody != PolicyMaxBody, "got %s %d", route.Pattern,
		route.MaxBody)
	for status, codes := range plain.Codes {
		for _, code := range codes {
			failIf(t, route.Refuse(code).Status != status, "got %s moved off %d", code, status)
		}
	}
	for code, status := range map[string]int{
		CodeFirstPolicyNoSetting: http.StatusForbidden, CodeFirstPolicyDigestMismatch: http.StatusForbidden,
		CodeFirstPolicyAlreadyEnrolled: http.StatusConflict,
	} {
		failIf(t, route.Refuse(code).Status != status, "got %s answering %d, want %d", code,
			route.Refuse(code).Status, status)
	}
	wantCodesAnswered(t, route)
	failIf(t, slices.Contains(PolicyRoute().Codes[http.StatusForbidden], CodeFirstPolicyNoSetting),
		"got PolicyRoute changed by PolicyUploadRoute")
}

// @obligation AC-38 EF-02
// TestAC38EF02RoutesEqualTheirSchemas proves the pull and run log routes carry the route and body limit their
// document schemas name and refuse with exactly the codes those schemas list.
func TestAC38EF02RoutesEqualTheirSchemas(t *testing.T) {
	for name, route := range map[string]Route{"pull-request.json": PullRoute(), "run-log-read.json": RunLogRoute()} {
		t.Run(name, func(t *testing.T) {
			want := readDocumentRoute(t, name)
			failIf(t, route.Pattern != want.Route || route.MaxBody != want.MaxBody, "got %s %d, want %s %d",
				route.Pattern, route.MaxBody, want.Route, want.MaxBody)
			got, all := slices.Sorted(slices.Values(routeCodes(route))), slices.Sorted(slices.Values(want.Refusals))
			failIf(t, !slices.Equal(got, all), "got codes %v, want %v", got, all)
		})
	}
}

// @obligation AC-32
// @obligation AC-33
// TestAC32TheGateCodesAnswerTheirStatusWithTheirOwnSentence proves both location routes answer location-role-missing
// and location-role-refused 403, the deploy route answers its run codes 409, and each gate code has its own plain
// sentence; the missing role names the two settings to set.
func TestAC32TheGateCodesAnswerTheirStatusWithTheirOwnSentence(t *testing.T) {
	for _, route := range []Route{LocationRoute(), LocationEnvironmentRoute(), LocationDeployRoute()} {
		for _, code := range []string{CodeLocationRoleMissing, CodeLocationRoleRefused} {
			failIf(t, route.Refuse(code).Status != http.StatusForbidden, "%s: got %s off 403", route.Pattern, code)
		}
	}
	for _, code := range []string{CodeLocationNotAttached, CodeActionOffList, CodeRetryNextSync, CodeLocationShared} {
		got := LocationDeployRoute().Refuse(code).Status
		failIf(t, got != http.StatusConflict, "got %s answered %d, want 409", code, got)
	}
	fallback, seen := Sentence("no-such-code"), map[string]bool{}
	for _, code := range GateCodes() {
		sentence := Sentence(code)
		failIf(t, sentence == fallback || seen[sentence], "got %s with no sentence of its own", code)
		failIf(t, !strings.HasSuffix(sentence, ".") || keyOrPerson.MatchString(sentence), "got %q for %s", sentence,
			code)
		seen[sentence] = true
	}
	missing := Sentence(CodeLocationRoleMissing)
	failIf(t, !strings.Contains(missing, "BAORI_LOCATION_ROLE_ARN") ||
		!strings.Contains(missing, "BAORI_LOCATION_EXTERNAL_ID"), "got %q naming neither setting", missing)
}
