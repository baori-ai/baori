package s3_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/s3"
	"github.com/baori-ai/baori/runtime/internal/sigv4"
)

type fakeS3 struct {
	buckets   map[string]bool
	lifecycle map[string]string
	tags      map[string]string
	created   []string
	fail      string
	badXML    bool
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	bucket := strings.TrimPrefix(r.URL.Path, "/")
	body, _ := io.ReadAll(r.Body)
	part := "create"
	for _, one := range []string{"lifecycle", "tagging"} {
		if r.URL.Query().Has(one) {
			part = one
		}
	}
	if r.Method+" "+part == f.fail {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`<Error><Code>AccessDenied</Code></Error>`))
		return
	}
	if r.Method == http.MethodPut && r.Header.Get("Content-MD5") == "" && len(body) > 0 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if !md5Signed(r) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`<Error><Code>AccessDenied</Code><HeadersNotSigned>content-md5</HeadersNotSigned></Error>`))
		return
	}
	f.answer(w, r.Method, part, bucket, string(body))
}

func (f *fakeS3) answer(w http.ResponseWriter, method, part, bucket, body string) {
	switch method + " " + part {
	case "PUT create":
		if f.buckets[bucket] {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`<Error><Code>BucketAlreadyOwnedByYou</Code></Error>`))
			return
		}
		f.buckets[bucket], f.created = true, append(f.created, body)
	case "PUT lifecycle":
		f.lifecycle[bucket] = body
	case "PUT tagging":
		f.tags[bucket] = body
	case "GET lifecycle":
		if f.badXML {
			_, _ = w.Write([]byte(`<<`))
			return
		}
		_, _ = w.Write([]byte(f.lifecycle[bucket]))
	default:
		if !f.buckets[bucket] {
			w.WriteHeader(http.StatusNotFound)
		}
	}
}

func client(t *testing.T, region string) (*fakeS3, s3.Client) {
	t.Helper()
	fake := &fakeS3{buckets: map[string]bool{}, lifecycle: map[string]string{}, tags: map[string]string{}}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	return fake, s3.Client{Call: &call.Client{
		Settings: aws.Settings{Region: region, Endpoint: server.URL},
		Host:     s3.Service, Service: s3.Service, Retry: call.Retry{Attempts: 1},
	}}
}

//nolint:gocognit,gocyclo // one scenario, read top to bottom
func TestABucketIsCreatedOnceWithItsTagsAndLifecycle(t *testing.T) {
	fake, c := client(t, "eu-west-1")
	ctx := context.Background()
	for range 2 {
		if err := c.CreateBucket(ctx, "env1-data", map[string]string{"baori:managed": "true"},
			s3.DefaultRules()); err != nil {
			t.Fatalf("creating the bucket: %v", err)
		}
	}
	if len(fake.created) != 1 || !strings.Contains(fake.created[0], "<LocationConstraint>eu-west-1<") ||
		!strings.Contains(fake.tags["env1-data"], "<Key>baori:managed</Key>") {
		t.Fatalf("the bucket was created %d times with %v and tags %q", len(fake.created), fake.created, fake.tags)
	}
	read, err := c.Lifecycle(ctx, "env1-data")
	if err != nil || !reflect.DeepEqual(read, s3.DefaultRules()) {
		t.Fatalf("the lifecycle read back is %+v %v", read, err)
	}
	for _, rule := range read {
		if rule.ExpireDays != 0 {
			t.Fatalf("the default lifecycle expires data: %+v", rule)
		}
	}
	expiring := []s3.Rule{{ID: "tmp", Prefix: "tmp/", ExpireDays: 1}}
	if err := c.PutLifecycle(ctx, "env1-data", expiring); err != nil {
		t.Fatal(err)
	}
	if read, _ := c.Lifecycle(ctx, "env1-data"); !reflect.DeepEqual(read, expiring) {
		t.Fatalf("the chosen lifecycle reads %+v", read)
	}
	if found, err := c.Exists(ctx, "env1-data"); !found || err != nil {
		t.Fatalf("the bucket is not there: %v", err)
	}
	if found, err := c.Exists(ctx, "nope"); found || err != nil {
		t.Fatalf("a missing bucket gave %v %v", found, err)
	}
}

func TestTheHomeRegionSendsNoLocationAndRefusalsAreReported(t *testing.T) {
	fake, c := client(t, "us-east-1")
	ctx := context.Background()
	if err := c.CreateBucket(ctx, "b", nil, s3.DefaultRules()); err != nil || fake.created[0] != "" {
		t.Fatalf("the home region gave %v %q", err, fake.created)
	}
	if err := c.PutLifecycle(ctx, "b", nil); err == nil {
		t.Fatal("an empty lifecycle was written")
	}
	for _, failing := range []string{"PUT create", "PUT tagging", "PUT lifecycle"} {
		fake.fail = failing
		if err := c.CreateBucket(ctx, "c", nil, s3.DefaultRules()); err == nil {
			t.Fatalf("a refused %s went unnoticed", failing)
		}
	}
	fake.fail = "GET lifecycle"
	if _, err := c.Lifecycle(ctx, "b"); err == nil {
		t.Fatal("a refused read went unnoticed")
	}
	fake.fail, fake.badXML = "", true
	if _, err := c.Lifecycle(ctx, "b"); err == nil {
		t.Fatal("a lifecycle that is not XML was read")
	}
}

// md5Signed answers as real S3 does: a request that carries Content-MD5 must name it in its SignedHeaders.
func md5Signed(r *http.Request) bool {
	if r.Header.Get("Content-MD5") == "" {
		return true
	}
	parsed, err := sigv4.Parse(r.Header.Get("Authorization"))
	return err == nil && slices.Contains(parsed.Headers, "content-md5")
}

// TestAC4EveryBucketWriteSignsItsContentMD5 creates a bucket outside us-east-1, so the location, the tags and the
// lifecycle each carry a body and a Content-MD5, against a fake that refuses an unsigned one as real S3 did.
func TestAC4EveryBucketWriteSignsItsContentMD5(t *testing.T) {
	fake, c := client(t, "eu-west-3")
	if err := c.CreateBucket(context.Background(), "env1-data", map[string]string{"baori:managed": "true"},
		s3.DefaultRules()); err != nil {
		t.Fatalf("got %v, want the bucket created with every write signed", err)
	}
	if got, want := len(fake.created), 1; got != want {
		t.Fatalf("buckets created: got %d, want %d", got, want)
	}
}
