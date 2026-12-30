package driver_test

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
)

// fakeAWS answers every call the driver makes on one address, as the emulator does, keeping just enough state for
// the conformance suite, and can refuse or throttle any operation.
type fakeAWS struct {
	mu        sync.Mutex
	url       string
	roles     map[string]map[string]string
	functions map[string]*function
	apis      map[string]map[string]any
	tagged    map[string]map[string]string
	secrets   map[string]string
	schedules map[string]map[string]any
	groups    map[string]int
	// answers maps an operation to the statuses it answers in turn before succeeding.
	answers map[string][]int
	calls   map[string]int
	nextID  int
	// lost maps an operation to how many times it is carried out and then answered with a server error.
	lost      map[string]int
	lifecycle map[string]string
	root      bool
	// policies maps a role to the inline policy document last written to it.
	policies map[string]string
	// permissions are the statements added to the functions' resource policies, in order.
	permissions []map[string]any
	// boundaries maps a role to the permissions boundary it holds.
	boundaries map[string]string
	// granted are the actions the simulation allows; unbounded allows the role writes whatever boundary a request
	// names, as the grant made before the boundary does.
	granted   map[string]bool
	unbounded bool
	// admin allows every action on every resource whatever boundary a request names, as * or iam:* on * does.
	admin bool
	// refuseBoundary is a role whose next boundary attach is refused, as a stop halfway through.
	refuseBoundary string
	// page is how many APIs one list answer holds before it gives a next token; zero holds them all.
	page int
	// invoked answers an invoke of a function with its payload, as the function would; nil answers an empty object.
	invoked func(payload []byte) (int, any)
	// denied is a Query action the caller has no right to.
	denied string
}

// opVersions lists the versions of a function, and fieldWords names what one is described by.
const (
	opVersions = "GET 2015-03-31 functions versions"
	fieldWords = "Description"
)

// opInvoke is an invoke of a function.
const opInvoke = "POST 2015-03-31 functions invocations"

type function struct {
	config map[string]any
	// address is the function address of the live alias: its qualifier, sign-in and invoke mode.
	address  map[string]string
	versions []map[string]string
	// settings are the environment variables each version was published with.
	settings []any
	alias    string
	// words is the live alias's description.
	words string
	lanes *int
	image string
	// retries is the MaximumRetryAttempts of the function's asynchronous invocations by qualifier ("" for the
	// unqualified function), empty until set.
	retries map[string]any
}

// policyKey is where the fake keeps an inline policy: under the role's name when the policy is named after the role,
// and under role/policy otherwise.
func policyKey(role, policy string) string {
	if policy == role {
		return role
	}
	return role + "/" + policy
}

func newFakeAWS(t *testing.T) *fakeAWS {
	t.Helper()
	fake := &fakeAWS{
		roles: map[string]map[string]string{}, functions: map[string]*function{}, apis: map[string]map[string]any{},
		tagged: map[string]map[string]string{}, secrets: map[string]string{}, schedules: map[string]map[string]any{},
		groups: map[string]int{}, answers: map[string][]int{}, calls: map[string]int{}, lost: map[string]int{},
		lifecycle: map[string]string{}, policies: map[string]string{}, boundaries: map[string]string{},
		granted: map[string]bool{actionCreateRole: true},
	}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	fake.url = server.URL
	return fake
}

func (f *fakeAWS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	operation := operationOf(r, body)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls[operation]++
	if queued := f.answers[operation]; len(queued) > 0 {
		f.answers[operation] = queued[1:]
		w.WriteHeader(queued[0])
		code := "InternalFailure"
		if queued[0] == http.StatusBadRequest {
			code = "ThrottlingException"
		}
		if queued[0] == http.StatusForbidden {
			code = "AccessDeniedException"
		}
		_, _ = fmt.Fprintf(w, `{"__type":%q}`, code)
		return
	}
	status, answer := f.answer(operation, r, body)
	if f.lost[operation] > 0 {
		f.lost[operation]--
		status, answer = http.StatusInternalServerError, errorCode("InternalFailure")
	}
	if text, isText := answer.(string); isText {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(text))
		return
	}
	if code, isError := answer.(errorCode); isError {
		w.Header().Set("X-Amzn-Errortype", string(code))
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(answer)
}

type errorCode string

// operationOf names a call: its JSON target, its Query action, or its method and the path's shape.
func operationOf(r *http.Request, body []byte) string {
	if target := r.Header.Get("X-Amz-Target"); target != "" {
		return target[strings.LastIndex(target, ".")+1:]
	}
	if form, err := url.ParseQuery(string(body)); err == nil && form.Get("Action") != "" {
		return form.Get("Action")
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	switch {
	case parts[0] == "schedule-groups" || parts[0] == "schedules":
		return r.Method + " " + parts[0]
	case len(parts) == 1:
		return r.Method + " bucket " + r.URL.RawQuery
	}
	shape := []string{r.Method}
	for at, part := range parts {
		if at < 2 || at%2 == 1 {
			shape = append(shape, part)
		}
	}
	return strings.Join(shape, " ")
}

func (f *fakeAWS) answer(operation string, r *http.Request, body []byte) (int, any) {
	var in map[string]any
	_ = json.Unmarshal(body, &in)
	if parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/"); len(parts) > 2 && parts[1] == "functions" &&
		f.functions[parts[2]] == nil {
		return http.StatusNotFound, errorCode("ResourceNotFoundException")
	}
	for _, handler := range []func(string, *http.Request, map[string]any, []byte) (int, any, bool){
		f.identity, f.lambda, f.lambdaVersions, f.eventConfig, f.functionAddress, f.gateway, f.data, f.schedule,
		f.database,
	} {
		if status, answer, done := handler(operation, r, in, body); done {
			return status, answer
		}
	}
	return http.StatusOK, map[string]any{}
}

func (f *fakeAWS) id() string {
	f.nextID++
	return "a" + strconv.Itoa(f.nextID)
}

func (f *fakeAWS) identity(operation string, _ *http.Request, _ map[string]any, body []byte) (int, any, bool) {
	form, _ := url.ParseQuery(string(body))
	name := form.Get("RoleName")
	switch operation {
	case opCaller:
		if f.root {
			return http.StatusOK, `<R><GetCallerIdentityResult><Arn>arn:aws:iam::123456789012:root</Arn>` +
				`</GetCallerIdentityResult></R>`, true
		}
		return http.StatusOK, `<R><GetCallerIdentityResult><Arn>arn:aws:sts::123456789012:assumed-role/deployer/s` +
			`</Arn></GetCallerIdentityResult></R>`, true
	case opSimulate:
		return http.StatusOK, f.simulate(form), true
	case opPutBoundary:
		status, answer := f.putBoundary(name, form.Get("PermissionsBoundary"))
		return status, answer, true
	case "CreateRole":
		status, answer := f.createRole(name, form)
		return status, answer, true
	case "GetRole":
		status, answer := f.getRole(name)
		return status, answer, true
	case "TagRole", opRoleTags:
		status, answer := f.tagsOfRole(name, form)
		return status, answer, true
	case "PutRolePolicy":
		f.policies[policyKey(name, form.Get("PolicyName"))] = form.Get("PolicyDocument")
		return http.StatusOK, `<R/>`, true
	}
	return 0, nil, false
}

func roleTags(form url.Values) map[string]string {
	tags := map[string]string{}
	for at := 1; form.Get("Tags.member."+strconv.Itoa(at)+".Key") != ""; at++ {
		member := "Tags.member." + strconv.Itoa(at)
		tags[form.Get(member+".Key")] = form.Get(member + ".Value")
	}
	return tags
}

// tagsOfRole puts the tags a TagRole sends on the role and gives the tags the role has.
func (f *fakeAWS) tagsOfRole(name string, form url.Values) (int, string) {
	if f.roles[name] == nil {
		return http.StatusNotFound, noSuchRole
	}
	maps.Copy(f.roles[name], roleTags(form))
	var out strings.Builder
	for key, value := range f.roles[name] {
		out.WriteString("<member><Key>" + key + "</Key><Value>" + value + "</Value></member>")
	}
	return http.StatusOK, `<R><ListRoleTagsResult><Tags>` + out.String() + `</Tags></ListRoleTagsResult></R>`
}

func (f *fakeAWS) createRole(name string, form url.Values) (int, string) {
	if _, there := f.roles[name]; there {
		return http.StatusConflict, `<ErrorResponse><Error><Code>EntityAlreadyExists</Code></Error></ErrorResponse>`
	}
	f.roles[name] = roleTags(form)
	if boundary := form.Get("PermissionsBoundary"); boundary != "" {
		f.boundaries[name] = boundary
	}
	return http.StatusOK, `<R><CreateRoleResult><Role><Arn>arn:role/` + name + `</Arn></Role></CreateRoleResult></R>`
}

func (f *fakeAWS) putBoundary(name, boundary string) (int, string) {
	if _, there := f.roles[name]; !there {
		return http.StatusNotFound, noSuchRole
	}
	if name == f.refuseBoundary {
		f.refuseBoundary = ""
		return http.StatusForbidden, `<ErrorResponse><Error><Code>AccessDenied</Code></Error></ErrorResponse>`
	}
	f.boundaries[name] = boundary
	return http.StatusOK, `<R/>`
}

func (f *fakeAWS) getRole(name string) (int, string) {
	if _, there := f.roles[name]; !there {
		return http.StatusNotFound, noSuchRole
	}
	held := ""
	if boundary := f.boundaries[name]; boundary != "" {
		held = `<PermissionsBoundary><PermissionsBoundaryArn>` + boundary +
			`</PermissionsBoundaryArn></PermissionsBoundary>`
	}
	return http.StatusOK, `<R><GetRoleResult><Role><Arn>arn:role/` + name + `</Arn>` + held + `</Role></GetRoleResult></R>`
}

const noSuchRole = `<ErrorResponse><Error><Code>NoSuchEntity</Code></Error></ErrorResponse>`

// simulate answers the policy simulation from the granted actions: a role write is allowed only when the request names
// the boundary, unless the grant is the one made before the boundary.
func (f *fakeAWS) simulate(form url.Values) string {
	var out strings.Builder
	named := form.Get("ContextEntries.member.1.ContextKeyValues.member.1")
	for at := 1; form.Get("ActionNames.member."+strconv.Itoa(at)) != ""; at++ {
		action := form.Get("ActionNames.member." + strconv.Itoa(at))
		allowed := f.allows(form, action, named)
		decision := "implicitDeny"
		if allowed {
			decision = "allowed"
		}
		out.WriteString("<member><EvalActionName>" + action + "</EvalActionName><EvalDecision>" + decision +
			"</EvalDecision></member>")
	}
	return `<R><SimulatePrincipalPolicyResult><EvaluationResults>` + out.String() +
		`</EvaluationResults></SimulatePrincipalPolicyResult></R>`
}

// allows is one simulated decision: a scoped grant holds the role writes on the baori- roles only, never on every
// resource, and only with the boundary named unless it is the grant made before the boundary.
func (f *fakeAWS) allows(form url.Values, action, named string) bool {
	if f.admin {
		return true
	}
	allowed := f.granted[action]
	if !slices.Contains(boundedWrites(), action) {
		return allowed
	}
	if resource := form.Get("ResourceArns.member.1"); resource == "" || resource == "*" {
		return false
	}
	return allowed && (f.unbounded || named == driver.BoundaryARN(account))
}

func boundedWrites() []string {
	return []string{actionCreateRole, "iam:PutRolePolicy", "iam:PutRolePermissionsBoundary", "iam:AttachRolePolicy"}
}
