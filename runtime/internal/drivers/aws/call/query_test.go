package call_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
)

const (
	queryVersion = "2014-10-31"
	describe     = "DescribeDBClusters"
	formType     = "application/x-www-form-urlencoded; charset=utf-8"
	fieldAction  = "Action"
)

type described struct {
	IDs []string `xml:"DescribeDBClustersResult>DBClusters>DBCluster>DBClusterIdentifier"`
}

func TestAQueryCallSendsItsFormAtTheVersionAndReadsTheXMLAnswer(t *testing.T) {
	client, _, seen := serve(t, answer{status: 200, body: `<DescribeDBClustersResponse><DescribeDBClustersResult>` +
		`<DBClusters><DBCluster><DBClusterIdentifier>run</DBClusterIdentifier></DBCluster></DBClusters>` +
		`</DescribeDBClustersResult></DescribeDBClustersResponse>`})
	var out described
	err := client.Query(context.Background(), queryVersion, url.Values{fieldAction: {describe}}, &out)
	if err != nil || len(out.IDs) != 1 || out.IDs[0] != "run" {
		t.Fatalf("the query gave %v %+v", err, out)
	}
	checkForm(t, (*seen)[0])
}

// checkForm proves a query was posted to the root, signed, as a form carrying the version and the action.
func checkForm(t *testing.T, got *http.Request) {
	t.Helper()
	if got.Method != http.MethodPost || got.URL.Path != "/" || got.Header.Get("Content-Type") != formType ||
		got.Header.Get("Authorization") == "" {
		t.Fatalf("the query was sent as %s %s %v", got.Method, got.URL.Path, got.Header)
	}
	if err := got.ParseForm(); err != nil {
		t.Fatalf("the form cannot be read: %v", err)
	}
	if got.PostForm.Get("Version") != queryVersion || got.PostForm.Get(fieldAction) != describe {
		t.Fatalf("the form was %v", got.PostForm)
	}
}

func TestAQueryCallWithNoOutIgnoresTheAnswerBody(t *testing.T) {
	client, calls, _ := serve(t, answer{status: 200, body: `not xml at all`})
	if err := client.Query(context.Background(), queryVersion, url.Values{fieldAction: {"CreateDBCluster"}},
		nil); err != nil || calls.Load() != 1 {
		t.Fatalf("a query with no out gave %v after %d calls", err, calls.Load())
	}
}

func TestAMalformedQueryAnswerNamesTheActionAndNoValueSent(t *testing.T) {
	client, _, _ := serve(t, answer{status: 200, body: `<DescribeDBClustersResponse><unclosed>`})
	var out described
	values := url.Values{fieldAction: {describe}, "DBClusterIdentifier": {"private-run-name"}}
	err := client.Query(context.Background(), queryVersion, values, &out)
	if err == nil || !strings.Contains(err.Error(), "the answer to "+describe+" is not the XML expected") {
		t.Fatalf("a malformed answer gave %v", err)
	}
	if strings.Contains(err.Error(), "private-run-name") {
		t.Fatalf("the error names a value sent: %q", err)
	}
}

func TestAQueryRefusalIsTheAWSErrorAndIsNotRetried(t *testing.T) {
	client, calls, _ := serve(t, answer{status: 400, body: `<ErrorResponse><Error><Code>InvalidParameterValue</Code>` +
		`</Error></ErrorResponse>`})
	var out described
	err := client.Query(context.Background(), queryVersion, url.Values{fieldAction: {describe}}, &out)
	if !call.Is(err, "InvalidParameterValue") || calls.Load() != 1 || len(out.IDs) != 0 {
		t.Fatalf("a refused query gave %v after %d calls into %+v", err, calls.Load(), out)
	}
}

func TestAQueryThrottledThenAnsweredIsRetried(t *testing.T) {
	client, calls, _ := serve(t,
		answer{status: 400, body: `<ErrorResponse><Error><Code>Throttling</Code></Error></ErrorResponse>`},
		answer{status: 200, body: `<DescribeDBClustersResponse/>`})
	var out described
	if err := client.Query(context.Background(), queryVersion, url.Values{fieldAction: {describe}},
		&out); err != nil || calls.Load() != 2 {
		t.Fatalf("a throttled query gave %v after %d calls", err, calls.Load())
	}
}

func TestAJSONOrRESTRefusalIsGivenBackAndNothingIsRead(t *testing.T) {
	refusal := answer{status: 400, body: `{"__type":"com.amazonaws.lambda#ResourceNotFoundException","Name":"kept"}`}
	client, _, _ := serve(t, refusal)
	var out struct{ Name string }
	if err := client.JSON(context.Background(), "1.0", "x.Get", struct{}{}, &out); !call.Is(err,
		"ResourceNotFoundException") || out.Name != "" {
		t.Fatalf("a refused JSON call gave %v into %+v", err, out)
	}
	if err := client.REST(context.Background(), http.MethodGet, "/2015-03-31/functions/f", nil, nil,
		&out); !call.Is(err, "ResourceNotFoundException") || out.Name != "" {
		t.Fatalf("a refused REST call gave %v into %+v", err, out)
	}
}
