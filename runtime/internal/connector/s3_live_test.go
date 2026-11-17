package connector_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/sigv4"
)

const (
	s3Name     = "s3"
	s3Bucket   = "example-reports"
	s3Virtual  = s3Bucket + ".s3.eu-west-1.amazonaws.com"
	s3Endpoint = "objects.example-storage.com"
	s3KeyID    = "AKIDFIXTURE7Q2PLANTED"
	s3Secret   = "fixture-planted-9vT3-QmZx81"
	s3Account  = "account"
	s3Secrets  = "secret"
	s3Object   = "reports/2026/november.csv"
	s3Public   = "203.0.113.90"
	s3Get      = "get-object"
	s3Head     = "head-object"
	s3List     = "list-objects"
	s3Put      = "put-object"
	s3KeyField = "Key"
	s3CSV      = "text/csv"
)

func s3Clock() time.Time {
	return time.Date(2026, 11, 17, 9, 30, 0, 0, time.UTC)
}

type s3Rig struct {
	t     *testing.T
	run   *connector.Executor
	store *vendortest.Server
	said  *strings.Builder
	host  string
}

type s3Shape struct {
	host, region, addressing, secret string
}

func virtualShape() s3Shape {
	return s3Shape{host: s3Virtual, region: "eu-west-1", addressing: "virtual", secret: s3Secret}
}

func pathShape() s3Shape {
	return s3Shape{host: s3Endpoint, region: "auto", addressing: "path", secret: s3Secret}
}

func openS3(t *testing.T, shape s3Shape, lookups ...string) *s3Rig {
	t.Helper()
	built, err := connections.LoadTools("testdata/s3-tools.json")
	if err != nil {
		t.Fatal(err)
	}
	r := &s3Rig{t: t, store: vendortest.New(shape.host), said: &strings.Builder{}, host: shape.host}
	t.Cleanup(r.store.Close)
	r.store.Verify(vendortest.SigV4{AccessKey: s3KeyID, Secret: s3Secret, Region: shape.region, Service: "s3"}.Verify)
	named := connections.Connection{
		Driver: s3Name, Hosts: []string{shape.host}, Server: "https://" + shape.host,
		Settings: map[string]any{
			chimpSite: shape.host, s3Account: s3Bucket, "region": shape.region, "addressing": shape.addressing,
		},
		Env: []connections.EnvKey{
			{Setting: keySetting, Key: "AWS_ACCESS_KEY_ID"}, {Setting: s3Secrets, Key: "AWS_SECRET_ACCESS_KEY"},
		},
		SignIn: &connections.SignIn{Kind: connections.SignInKey, SigV4: "s3"},
	}
	fence := connections.Fence{
		Resolver: vendortest.NewResolver().Answer(shape.host, append(lookups, s3Public)[:max(len(lookups), 1)]...),
		Dial:     r.store.Dial, Roots: r.store.Roots(),
	}
	planted := map[string]string{"AWS_ACCESS_KEY_ID": s3KeyID, "AWS_SECRET_ACCESS_KEY": shape.secret}
	r.run = &connector.Executor{Tools: built, Now: s3Clock, Source: connector.Source{
		Table:  &connections.Table{Format: 1, Connections: map[string]connections.Connection{s3Name: named}},
		Env:    func(key string) string { return planted[key] },
		Logger: slog.New(slog.NewTextHandler(r.said, nil)), Fence: fence,
	}, Sleep: func(context.Context, time.Duration) error { return nil }}
	return r
}

func (r *s3Rig) call(grant string, input map[string]any) (map[string]any, error) {
	r.t.Helper()
	tool, ok := r.run.Tools.Find(s3Name + "/" + grant)
	if !ok {
		r.t.Fatalf("%s is not among the built tools", grant)
	}
	output, err := r.run.Run(connector.WithOperation(context.Background(), "op-s3"), tool, input)
	held, _ := output.(map[string]any)
	return held, err
}

func object() map[string]any {
	return map[string]any{s3KeyField: s3Object}
}

func TestAC66AVirtualHostedReadIsSignedAndTheFixtureRecomputesItsSignature(t *testing.T) {
	r := openS3(t, virtualShape())
	r.store.Script(vendortest.Answer{Body: "month,orders\n", Header: map[string]string{contentType: s3CSV}})
	output, err := r.call(s3Get, object())
	if err != nil || output["content"] != "month,orders\n" {
		t.Fatalf("get-object gave %v %v", output, err)
	}
	seen := r.store.Seen()[0]
	if seen.Host != s3Virtual || seen.Path != "/"+s3Object ||
		seen.Query != "response-content-type=application%2Foctet-stream" ||
		seen.Header.Get(sigv4.HeaderDate) != "20261117T093000Z" {
		t.Fatalf("get-object sent %+v", seen)
	}
	scope := "Credential=" + s3KeyID + "/20261117/eu-west-1/s3/aws4_request"
	if !strings.Contains(seen.Header.Get("Authorization"), scope) {
		t.Fatalf("the credential scope is %s", seen.Header.Get("Authorization"))
	}
}

func TestAC66APathStyleReadOnACompatibleEndpointNamesTheBucketInThePathAndIsVerified(t *testing.T) {
	r := openS3(t, pathShape())
	xml := map[string]string{contentType: "application/xml"}
	r.store.Script(vendortest.Answer{Body: "<ListBucketResult/>", Header: xml})
	output, err := r.call(s3List, map[string]any{"prefix": "reports/2026 q4/", "max-keys": float64(1000)})
	if err != nil || output["mediaType"] != "application/xml" {
		t.Fatalf("list-objects gave %v %v", output, err)
	}
	seen := r.store.Seen()[0]
	if seen.Host != s3Endpoint || seen.Path != "/"+s3Bucket ||
		seen.Query != "list-type=2&max-keys=1000&prefix=reports%2F2026%20q4%2F" {
		t.Fatalf("list-objects sent %+v", seen)
	}
}

func TestAC66AWrongSecretIsRefusedByTheFixtureSoItAcceptsNoUnsignedRequest(t *testing.T) {
	for _, shape := range []s3Shape{virtualShape(), pathShape()} {
		wrong := shape
		wrong.secret = "not-the-secret"
		r := openS3(t, wrong)
		_, err := r.call(s3Head, object())
		if !errors.Is(err, connector.ErrSignIn) || len(r.store.Seen()) != 1 || r.store.Executed() != 0 {
			t.Fatalf("a %s call with the wrong secret gave %v", shape.addressing, err)
		}
	}
}

func TestAC66AHeadGivesOnlyTheHeadersItsOutputNames(t *testing.T) {
	r := openS3(t, virtualShape())
	r.store.Script(vendortest.Answer{Header: map[string]string{
		contentType: s3CSV, "ETag": `"9b2cf535f27731c974343645a3985328"`, "x-amz-meta-note": "planted",
		"Last-Modified": "Tue, 17 Nov 2026 09:00:00 GMT",
	}})
	output, err := r.call(s3Head, object())
	if err != nil || output["etag"] != `"9b2cf535f27731c974343645a3985328"` || output["content-type"] != s3CSV ||
		output["x-amz-meta-note"] != nil || r.store.Seen()[0].Method != http.MethodHead {
		t.Fatalf("head-object gave %v %v", output, err)
	}
}

func TestAC66APutSendsItsTextWithItsHashAndChecksumSignedAndIsNeverSentTwice(t *testing.T) {
	r := openS3(t, pathShape())
	r.store.Script(vendortest.Answer{Header: map[string]string{"ETag": `"abc"`}})
	input := object()
	input["body"] = "month,orders\nnovember,42\n"
	output, err := r.call(s3Put, input)
	if err != nil || output["etag"] != `"abc"` {
		t.Fatalf("put-object gave %v %v", output, err)
	}
	seen := r.store.Seen()[0]
	signed := seen.Header.Get("Authorization")
	covered := "SignedHeaders=content-type;host;x-amz-checksum-sha256;x-amz-content-sha256;x-amz-date"
	if seen.Method != http.MethodPut || seen.Path != "/"+s3Bucket+"/"+s3Object || string(seen.Body) != input["body"] ||
		seen.Header.Get(sigv4.HeaderChecksumSHA256) == "" || !strings.Contains(signed, covered) {
		t.Fatalf("put-object sent %+v", seen)
	}
	r.store.Script(vendortest.Answer{Status: http.StatusServiceUnavailable})
	if _, err := r.call(s3Put, input); err == nil || len(r.store.Seen()) != 2 {
		t.Fatalf("a put answered 503 was sent %d times: %v", len(r.store.Seen())-1, err)
	}
}

func TestAC29AKeyThatClimbsStartsAtTheRootOrNamesAnotherBucketIsRefusedBeforeAnyCall(t *testing.T) {
	r := openS3(t, pathShape())
	for _, key := range []string{
		"../other-bucket/x", "reports/../../x", "/other-bucket/x", "%2e%2e/x", "%2E%2E%2Fx", `reports\..\x`, "a//b",
		".", "s3://other-bucket/x", "arn:aws:s3:::other-bucket/x", "reports/\x00x",
	} {
		if _, err := r.call(s3Get, map[string]any{s3KeyField: key}); err == nil {
			t.Errorf("the key %q was taken", key)
		}
	}
	if _, err := r.call(s3Get, map[string]any{"Bucket": "other-bucket", s3KeyField: s3Object}); err == nil {
		t.Error("another bucket was taken")
	}
	if len(r.store.Seen()) != 0 || len(r.store.Dialed()) != 0 {
		t.Fatalf("%d requests left", len(r.store.Seen()))
	}
}

func TestAC66AListOfMoreThanAThousandKeysIsRefusedBeforeAnyCall(t *testing.T) {
	r := openS3(t, virtualShape())
	if _, err := r.call(s3List, map[string]any{"max-keys": float64(1001)}); err == nil || len(r.store.Seen()) != 0 {
		t.Fatalf("a list of 1001 keys gave %v", err)
	}
}

func TestAC66AnEndpointThatResolvesToAPrivateAddressIsNeverReached(t *testing.T) {
	for _, inside := range []string{"10.0.0.8", "127.0.0.1", "169.254.169.254", "fd00::1"} {
		r := openS3(t, pathShape(), inside)
		_, err := r.call(s3Get, object())
		if !fenced(err) || len(r.store.Seen()) != 0 {
			t.Errorf("an endpoint answering %s gave %v", inside, err)
		}
	}
}
