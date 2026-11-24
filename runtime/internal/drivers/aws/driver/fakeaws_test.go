package driver_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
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
	// page is how many APIs one list answer holds before it gives a next token; zero holds them all.
	page int
}

type function struct {
	config map[string]any
	// address is the function address of the live alias: its qualifier, sign-in and invoke mode.
	address  map[string]string
	versions []map[string]string
	alias    string
	lanes    *int
	image    string
}

func newFakeAWS(t *testing.T) *fakeAWS {
	t.Helper()
	fake := &fakeAWS{
		roles: map[string]map[string]string{}, functions: map[string]*function{}, apis: map[string]map[string]any{},
		tagged: map[string]map[string]string{}, secrets: map[string]string{}, schedules: map[string]map[string]any{},
		groups: map[string]int{}, answers: map[string][]int{}, calls: map[string]int{}, lost: map[string]int{},
		lifecycle: map[string]string{}, policies: map[string]string{},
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
		_, _ = w.Write([]byte(text)) //nolint:gosec // a test fake writes its own fixed answer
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
		f.identity, f.lambda, f.lambdaVersions, f.functionAddress, f.gateway, f.data, f.schedule,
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

//nolint:gocyclo // one scenario, read top to bottom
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
		return http.StatusOK, `<R><SimulatePrincipalPolicyResult><EvaluationResults><member><EvalActionName>` +
			`iam:CreateRole</EvalActionName><EvalDecision>allowed</EvalDecision></member></EvaluationResults>` +
			`</SimulatePrincipalPolicyResult></R>`, true
	case "CreateRole":
		if _, there := f.roles[name]; there {
			return http.StatusConflict, `<ErrorResponse><Error><Code>EntityAlreadyExists</Code></Error></ErrorResponse>`, true
		}
		tags := map[string]string{}
		for at := 1; form.Get("Tags.member."+strconv.Itoa(at)+".Key") != ""; at++ {
			member := "Tags.member." + strconv.Itoa(at)
			tags[form.Get(member+".Key")] = form.Get(member + ".Value")
		}
		f.roles[name] = tags
		arn := `<R><CreateRoleResult><Role><Arn>arn:role/` + name + `</Arn></Role></CreateRoleResult></R>`
		return http.StatusOK, arn, true
	case "GetRole":
		return http.StatusOK, `<R><GetRoleResult><Role><Arn>arn:role/` + name + `</Arn></Role></GetRoleResult></R>`, true
	case opRoleTags:
		var out strings.Builder
		for key, value := range f.roles[name] {
			out.WriteString("<member><Key>" + key + "</Key><Value>" + value + "</Value></member>")
		}
		return http.StatusOK, `<R><ListRoleTagsResult><Tags>` + out.String() + `</Tags></ListRoleTagsResult></R>`, true
	case "PutRolePolicy":
		f.policies[name] = form.Get("PolicyDocument")
		return http.StatusOK, `<R/>`, true
	}
	return 0, nil, false
}
