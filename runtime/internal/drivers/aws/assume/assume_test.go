package assume

import (
	"context"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
)

const (
	roleARN    = "arn:aws:iam::123456789012:role/baori-location"
	externalID = "customer-external-id-7"
	baseKey    = "AKIABASEKEY"
	region     = "eu-west-1"
	location   = "acme-prod"
	otherKey   = "BAORI_BASE_IMAGE"
)

// fakeSTS is a local STS: it keeps each request's form and authorisation and answers each call in turn.
type fakeSTS struct {
	mu      sync.Mutex
	forms   []map[string]string
	auths   []string
	answers []func(w http.ResponseWriter, call int)
}

func (f *fakeSTS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	f.mu.Lock()
	form := map[string]string{}
	for key := range r.PostForm {
		form[key] = r.PostForm.Get(key)
	}
	f.forms = append(f.forms, form)
	f.auths = append(f.auths, r.Header.Get("Authorization"))
	at := len(f.forms)
	f.mu.Unlock()
	f.answers[min(at, len(f.answers))-1](w, at)
}

// granted answers fresh credentials numbered by the call, so a reader from an earlier call shows if it was reused.
func granted(w http.ResponseWriter, at int) {
	n := strconv.Itoa(at)
	_, _ = fmt.Fprintf(w, `<AssumeRoleResponse><AssumeRoleResult><Credentials><AccessKeyId>ASIA%s</AccessKeyId>`+
		`<SecretAccessKey>secret-%s</SecretAccessKey><SessionToken>token-%s</SessionToken>`+
		`<Expiration>2026-12-08T12:15:00Z</Expiration></Credentials></AssumeRoleResult></AssumeRoleResponse>`, n, n, n)
}

func refused(status int, code string) func(http.ResponseWriter, int) {
	return func(w http.ResponseWriter, _ int) {
		w.WriteHeader(status)
		_, _ = fmt.Fprintf(w, `<ErrorResponse><Error><Type>Sender</Type><Code>%s</Code>`+
			`<Message>not allowed</Message></Error><RequestId>r</RequestId></ErrorResponse>`, code)
	}
}

func serve(t *testing.T, answers ...func(http.ResponseWriter, int)) (*fakeSTS, Role) {
	t.Helper()
	fake := &fakeSTS{answers: answers}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	env := map[string]string{
		aws.EndpointKey: server.URL, call.KeyAccess: baseKey, call.KeySecret: "base-secret", otherKey: "image:1",
	}
	return fake, Role{ARN: roleARN, ExternalID: externalID, Env: func(key string) string { return env[key] }}
}

// @obligation AC-23
func TestAC23TwoGateCallsSendTwoAssumeRoleRequestsWithTheExternalIDFor900Seconds(t *testing.T) {
	fake, role := serve(t, granted)
	first, err := role.Credentials(context.Background(), region, location)
	if err != nil {
		t.Fatalf("the first call was refused: %v", err)
	}
	second, err := role.Credentials(context.Background(), region, location)
	if err != nil {
		t.Fatalf("the second call was refused: %v", err)
	}
	if len(fake.forms) != 2 {
		t.Fatalf("STS saw %d AssumeRole requests, want one per gate call", len(fake.forms))
	}
	checkAssumeRoleForms(t, fake)
	for key, want := range map[string][2]string{
		call.KeyAccess: {"ASIA1", "ASIA2"}, call.KeySecret: {"secret-1", "secret-2"}, call.KeyToken: {"token-1", "token-2"},
	} {
		if first(key) != want[0] || second(key) != want[1] {
			t.Fatalf("a gate call did not get the %s of its own AssumeRole call", key)
		}
	}
	if first(otherKey) != "image:1" || first(aws.EndpointKey) == "" {
		t.Fatal("the reader does not answer the connector's other settings")
	}
}

// checkAssumeRoleForms proves every request asked for the role with the external id, a 900 second session and the
// location's session name, signed with the base key for the regional STS host.
func checkAssumeRoleForms(t *testing.T, fake *fakeSTS) {
	t.Helper()
	want := map[string]string{
		"Action": "AssumeRole", "Version": "2011-06-15", "RoleArn": roleARN, "ExternalId": externalID,
		"DurationSeconds": "900", "RoleSessionName": "baori-" + location,
	}
	for at, form := range fake.forms {
		for key, value := range want {
			if form[key] != value {
				t.Fatalf("request %d sent %s=%q, want %q", at+1, key, form[key], value)
			}
		}
		auth := fake.auths[at]
		if !strings.Contains(auth, "Credential="+baseKey+"/") || !strings.Contains(auth, "/"+region+"/sts/aws4_request") {
			t.Fatalf("request %d was not signed for regional STS with the base key: %s", at+1, auth)
		}
	}
}

// @obligation AC-23
func TestAC23TheSTSHostIsTheRegionalOne(t *testing.T) {
	client := Role{}.client(region)
	if client.Base() != "https://sts.eu-west-1.amazonaws.com" || client.Global != "" || client.Service != "sts" {
		t.Fatalf("the STS client reaches %s signed as %s, want the regional host", client.Base(), client.Service)
	}
	if client.Retry.Attempts != 1 {
		t.Fatalf("the STS client tries %d times, want one", client.Retry.Attempts)
	}
}

// @obligation AC-23
func TestAC23NoCredentialIsCachedLoggedOrReturned(t *testing.T) {
	_, role := serve(t, granted)
	reader, err := role.Credentials(context.Background(), region, location)
	if err != nil {
		t.Fatalf("the call was refused: %v", err)
	}
	if strings.Contains(fmt.Sprintf("%p %+v", reader, role), "secret-1") {
		t.Fatal("printing the reader or the role shows the temporary secret")
	}
	files, err := parser.ParseFile(token.NewFileSet(), "assume.go", nil, parser.ImportsOnly)
	if err != nil {
		t.Fatalf("assume.go cannot be read: %v", err)
	}
	for _, imported := range files.Imports {
		switch strings.Trim(imported.Path.Value, `"`) {
		case "log", "log/slog", "os", "sync":
			t.Fatalf("assume.go imports %s, so it could log or keep a credential", imported.Path.Value)
		}
	}
}

// @obligation AC-24
func TestAC24AnSTSRefusalIsANamedErrorAndNoDriverIsBuilt(t *testing.T) {
	for _, refusal := range []struct {
		status int
		code   string
	}{
		{403, "AccessDenied"},
		{403, "ExpiredToken"},
		{403, "InvalidClientTokenId"},
		{400, "RegionDisabledException"},
		{500, "InternalFailure"},
	} {
		fake, role := serve(t, refused(refusal.status, refusal.code))
		reader, err := role.Credentials(context.Background(), region, location)
		if reader != nil || !errors.Is(err, ErrRefused) || !strings.HasPrefix(err.Error(), CodeRefused) {
			t.Fatalf("%s gave a reader %v and %v, want %s and no reader", refusal.code, reader != nil, err, CodeRefused)
		}
		if !call.Is(err, refusal.code) || !strings.Contains(err.Error(), refusal.code) {
			t.Fatalf("%s is not named in %v", refusal.code, err)
		}
		if strings.Contains(err.Error(), externalID) || strings.Contains(err.Error(), "base-secret") {
			t.Fatalf("the refusal shows a value: %v", err)
		}
		if len(fake.forms) != 1 {
			t.Fatalf("%s was asked %d times, want once with no retry", refusal.code, len(fake.forms))
		}
	}
}

// @obligation AC-24
func TestAC24AnAnswerWithoutTheCredentialsIsRefused(t *testing.T) {
	_, role := serve(t, func(w http.ResponseWriter, _ int) {
		_, _ = w.Write([]byte(`<AssumeRoleResponse><AssumeRoleResult><Credentials><AccessKeyId>ASIA1</AccessKeyId>` +
			`</Credentials></AssumeRoleResult></AssumeRoleResponse>`))
	})
	reader, err := role.Credentials(context.Background(), region, location)
	if reader != nil || !errors.Is(err, ErrRefused) {
		t.Fatalf("a partial answer gave a reader %v and %v", reader != nil, err)
	}
	_, role = serve(t, func(w http.ResponseWriter, _ int) { _, _ = w.Write([]byte(`<broken`)) })
	if reader, err = role.Credentials(context.Background(), region, location); reader != nil ||
		!errors.Is(err, ErrRefused) {
		t.Fatalf("an unreadable answer gave a reader %v and %v", reader != nil, err)
	}
}

// @obligation AC-24
func TestAC24AMissingRoleOrExternalIDIsNamedAndAsksNothing(t *testing.T) {
	fake, role := serve(t, granted)
	cases := []struct {
		role Role
		name string
		err  error
		zone string
	}{
		{Role{ExternalID: externalID, Env: role.Env}, KeyRoleARN, ErrMissing, region},
		{Role{ARN: roleARN, Env: role.Env}, KeyExternalID, ErrMissing, region},
		{role, "region", ErrRefused, " "},
	}
	for _, each := range cases {
		reader, err := each.role.Credentials(context.Background(), each.zone, location)
		if reader != nil || !errors.Is(err, each.err) || !strings.Contains(err.Error(), each.name) {
			t.Fatalf("a missing %s gave %v, want %v naming it", each.name, err, each.err)
		}
	}
	if len(fake.forms) != 0 {
		t.Fatalf("STS was asked %d times with nothing to assume", len(fake.forms))
	}
}

func TestTheSessionNameNamesTheLocationInTheCharactersSTSAccepts(t *testing.T) {
	if got := SessionName("acme prod/eu#1"); got != "baori-acme-prod-eu-1" {
		t.Fatalf("the session name is %q", got)
	}
	if got := SessionName(strings.Repeat("a", 100)); len(got) != 64 || !strings.HasPrefix(got, "baori-a") {
		t.Fatalf("a long location gave %q", got)
	}
	if got := SessionName("ok_+=,.@-Z9"); got != "baori-ok_+=,.@-Z9" {
		t.Fatalf("allowed characters were changed: %q", got)
	}
}
