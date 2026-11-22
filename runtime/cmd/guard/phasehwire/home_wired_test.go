package phasehwire_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire"
	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire/homes"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/hooks"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	"github.com/baori-ai/baori/runtime/internal/store/embedded"
)

// bucket is a fake S3 connection behind the guard's live connector: objects by key, listed as S3 lists them.
type bucket struct {
	mu      sync.Mutex
	objects map[string]string
	down    bool
	called  []string
}

var errBucketDown = errors.New("the bucket does not answer")

func (b *bucket) Call(_ context.Context, tool connections.Tool, input any) (any, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.called = append(b.called, tool.Connection+"/"+tool.Name)
	asked, _ := input.(map[string]any)
	key, _ := asked["Key"].(string)
	if b.down {
		return nil, errBucketDown
	}
	switch tool.Name {
	case "put-object":
		body, _ := asked["body"].(string)
		b.objects[key] = body
		return map[string]any{"etag": etagOf(body)}, nil
	case "get-object":
		return map[string]any{"content": b.objects[key]}, nil
	default:
		prefix, _ := asked["prefix"].(string)
		return map[string]any{"content": b.listing(prefix)}, nil
	}
}

func (b *bucket) listing(prefix string) string {
	keys := []string{}
	for key := range b.objects {
		if strings.HasPrefix(key, prefix) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	var out strings.Builder
	out.WriteString("<ListBucketResult><IsTruncated>false</IsTruncated>")
	for _, key := range keys {
		fmt.Fprintf(&out, "<Contents><Key>%s</Key><ETag>%s</ETag></Contents>", key, etagOf(b.objects[key]))
	}
	out.WriteString("</ListBucketResult>")
	return out.String()
}

func etagOf(body string) string {
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:8])
}

// s3Tools is the compiled tools table of an s3 connection: the documentHome tools and the read tool.
func s3Tools() *connections.Tools {
	tools := &connections.Tools{Format: 1, Tools: map[string]connections.Tool{}}
	accesses := map[string]string{"put-object": "write", "list-objects": accessRead, "get-object": accessRead}
	for name, access := range accesses {
		tools.Tools["s3/"+name] = connections.Tool{Connection: "s3", Source: "package", Access: access, Name: name}
	}
	return tools
}

// onBucket homes the knowledge set policies in the folder kb of the s3 connection, on the fake bucket.
func onBucket(b *bucket) option {
	return func(_ *guard, in *phasehwire.Inputs) {
		in.Usage = homes.Usage{Format: 1, Knowledge: map[string]homes.Set{
			policies: {Home: "s3", Folder: "kb"}, "faq": {Home: homes.RunDatabase},
		}}
		in.Driver = func(connection string) string { return map[string]string{"s3": "s3"}[connection] }
		in.Tools, in.Live = s3Tools(), b
	}
}

type envelope struct {
	State      string `json:"state"`
	Origin     string `json:"origin"`
	Lesson     string `json:"lesson"`
	ApprovedBy string `json:"approvedBy"`
	Data       string `json:"data"`
}

// @obligation AC-29
// TestAConnectionHomeIsWrittenAndReadOnceWired homes a set on a fake S3 connection, has Momo apply an approved
// knowledge lesson into it, and finds the lesson as one document in the set's folder only, read back by an agent's
// search through the connection as an approved passage. When the bucket stops answering, the search fails with the
// named error and answers nothing.
func TestAConnectionHomeIsWrittenAndReadOnceWired(t *testing.T) {
	b := &bucket{objects: map[string]string{}}
	g := wiredGuard(t, withApprovers(t), onBucket(b))
	g.startMomo(t)
	id := g.propose(t, "knowledge", "data", orderID, policies)
	g.answered(t, id)
	if kept := b.only(t, "kb/lesson-"+id+".json"); kept.State != hooks.StateApproved || kept.Lesson != id ||
		kept.ApprovedBy != approver || !strings.Contains(kept.Data, "order id") {
		t.Fatalf("the document is %+v", kept)
	}
	if found := g.search(t, policies, "order id"); !livePassage(found, "s3/policies", id) {
		t.Fatalf("an agent's search found %+v", found)
	}
	if !hasPart(g.w.Parts, homes.HomesPart) {
		t.Fatalf("the wired subject parts lack the knowledge homes: %v", g.w.Parts)
	}
	b.down = true
	search := kwire.Search{Tenant: tenant, Set: policies, Words: "order id"}
	if found, err := g.know.Driver.SearchWords(context.Background(), search); !errors.Is(err, hooks.ErrHomeUnreachable) ||
		found != nil {
		t.Fatalf("a search of a home that does not answer gave %+v (%v)", found, err)
	}
}

func hasPart(parts []hooks.SubjectPart, name string) bool {
	for _, part := range parts {
		if part.Name() == name {
			return true
		}
	}
	return false
}

// only reads the one document the bucket holds, at the key given.
func (b *bucket) only(t *testing.T, key string) envelope {
	t.Helper()
	var kept envelope
	if len(b.objects) != 1 || json.Unmarshal([]byte(b.objects[key]), &kept) != nil {
		t.Fatalf("the bucket holds %v, not one document at %s", b.objects, key)
	}
	return kept
}

// TestAHomeOnAConnectionWithNoDocumentsStopsTheGuard refuses a set homed on a connection whose driver keeps no
// documents, as baori build would have.
func TestAHomeOnAConnectionWithNoDocumentsStopsTheGuard(t *testing.T) {
	st := openStore(t)
	_, err := phasehwire.Wire(phasehwire.Inputs{
		Tables: st, Knowledge: &knowledgestep.Store{Driver: st.Knowledge(embedded.Name)},
		Usage:  homes.Usage{Knowledge: map[string]homes.Set{policies: {Home: "crm"}}},
		Driver: func(string) string { return hubspot },
	})
	if !errors.Is(err, homes.ErrNoHome) {
		t.Fatalf("wiring gave %v", err)
	}
}
