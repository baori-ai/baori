package dataapi

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// The answer real AWS gave a statement on a paused Aurora Serverless v2 cluster, captured word for word with
// `aws rds-data execute-statement --debug` on 2026-11-23 in eu-west-3 (the instance name is shortened as AWS printed
// it in the capture): the code is in the error type header and the body carries only a message.
const (
	realAWSResumingType = "DatabaseResumingException:http://internal.amazon.com/coral/com.amazon.rdsdataservice/"
	realAWSMessage      = `{"message":"The Aurora DB instance ... is resuming after being auto-paused. ` +
		`Please wait a few seconds and try again."}`
	realAWSNamespace = "http://internal.amazon.com/coral/com.amazon.rdsdataservice/"
	badRequest       = "BadRequestException"
)

// Proves AC-1.
func TestTheRealAWSResumingAnswerIsRetriedUntilTheStatementRunsOnce(t *testing.T) {
	api := &fakeAPI{realLeft: 3, realType: realAWSResumingType}
	db, clock := openFake(t, api)
	if _, err := db.ExecContext(context.Background(), `INSERT INTO runs (id) VALUES ($1)`, "r1"); err != nil {
		t.Fatalf("the real resuming answer was not retried: %v", err)
	}
	if api.applied != 1 {
		t.Fatalf("the statement ran %d times, not once", api.applied)
	}
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}
	if len(clock.slept) != len(want) {
		t.Fatalf("the store waited %v, want %v", clock.slept, want)
	}
	for at, wait := range want {
		if clock.slept[at] != wait {
			t.Fatalf("the store waited %v, want %v", clock.slept, want)
		}
	}
}

// Proves AC-2.
func TestTheRealAWSResumingAnswerPastTheBudgetGivesErrResuming(t *testing.T) {
	api := &fakeAPI{realLeft: 1000, realType: realAWSResumingType}
	db, clock := openFake(t, api)
	_, err := db.ExecContext(context.Background(), `INSERT INTO runs (id) VALUES ($1)`, "r1")
	if !errors.Is(err, ErrResuming) {
		t.Fatalf("a cluster still resuming past the budget gave %v, not ErrResuming", err)
	}
	var waited time.Duration
	for _, wait := range clock.slept {
		waited += wait
	}
	if waited < DefaultResumeBudget {
		t.Fatalf("the store gave up after %v, inside its %v budget", waited, DefaultResumeBudget)
	}
}

// Proves AC-3.
func TestCodeOfReadsTheErrorTypeHeaderBeforeTheBody(t *testing.T) {
	cases := []struct {
		name, header, body, want string
	}{
		{"the real resuming header", realAWSResumingType, realAWSMessage, resumeType},
		{"the header shape the AWS call tests use", "ResourceNotFoundException:http://x", ``, "ResourceNotFoundException"},
		{"a bare header", badRequest, ``, badRequest},
		{"a namespaced header", "com.amazon.rds#DatabaseResumingException:http://x", ``, resumeType},
		{
			"the header over a disagreeing body", badRequest + ":http://x", `{"__type":"svc#` + resumeType + `"}`,
			badRequest,
		},
		{"the emulator's body-only type", "", `{"__type":"com.amazon.rds#DatabaseResumingException"}`, resumeType},
		{"a message-only body with no header", "", realAWSMessage, unknownCode},
		{"a header naming nothing before its colon", ":http://x", ``, unknownCode},
	}
	for _, c := range cases {
		if got := codeOf(c.header, []byte(c.body)); got != c.want {
			t.Errorf("%s read as %q, want %q", c.name, got, c.want)
		}
	}
}

// Proves AC-3: the emulator's answer, with the code in the body alone, still resumes once the comparison is exact.
func TestTheEmulatorsBodyOnlyResumingAnswerIsStillRetried(t *testing.T) {
	api := &fakeAPI{resumeLeft: 1}
	db, _ := openFake(t, api)
	if _, err := db.ExecContext(context.Background(), `INSERT INTO runs (id) VALUES ($1)`, "r1"); err != nil {
		t.Fatalf("the emulator's resuming answer was not retried: %v", err)
	}
}

// Proves AC-4.
func TestARefusalNamesTheHeadersCodeAndNotTheMessageOrNamespace(t *testing.T) {
	api := &fakeAPI{realLeft: 1000, realType: badRequest + ":" + realAWSNamespace}
	db, clock := openFake(t, api)
	_, err := db.ExecContext(context.Background(), `INSERT INTO runs (id) VALUES ($1)`, "r1")
	if err == nil || !strings.Contains(err.Error(), "status 400 (BadRequestException)") {
		t.Fatalf("the refusal did not name the header's code: %v", err)
	}
	for _, leak := range []string{"Aurora DB instance", realAWSNamespace} {
		if strings.Contains(err.Error(), leak) {
			t.Fatalf("the refusal repeats %q: %v", leak, err)
		}
	}
	if len(api.paths) != 1 || len(clock.slept) != 0 {
		t.Fatalf("a refusal was retried: %d calls, waits %v", len(api.paths), clock.slept)
	}
}
