package sqlstore_test

import (
	"context"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/knowledge"
	"github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

const markerSet = "policies"

func TestAC35TheResumeMarkerOfASourceIsKeptInTheStoreAndReplaced(t *testing.T) {
	driver, db := knowledgeWithHandle(t)
	var markers knowledge.Markers = driver
	ctx := context.Background()
	scope := wire.Scope{Tenant: "t1", Set: markerSet, Source: "Policies"}
	if marker, err := markers.Marker(ctx, scope); err != nil || marker != "" {
		t.Fatalf("want no marker before the first sync, got %q %v", marker, err)
	}
	for _, marker := range []string{"s1", "s2"} {
		if err := markers.KeepMarker(ctx, scope, marker); err != nil {
			t.Fatal(err)
		}
	}
	if marker, _ := markers.Marker(ctx, scope); marker != "s2" {
		t.Fatalf("want the last marker kept, got %q", marker)
	}
	other := scope
	other.Tenant = "t2"
	if marker, _ := markers.Marker(ctx, other); marker != "" {
		t.Fatal("a marker crossed tenants")
	}
	breakWith(t, db, "DROP TABLE knowledge_sync")
	if _, err := markers.Marker(ctx, scope); err == nil {
		t.Fatal("a store that cannot read its markers gave none and no error")
	}
	if err := markers.KeepMarker(ctx, scope, "s3"); err == nil {
		t.Fatal("a store that cannot keep a marker said it did")
	}
}
