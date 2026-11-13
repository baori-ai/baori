package schema_test

import (
	"errors"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/store/schema"
)

func TestAC4ASchemaIsCreatedMigratedStartedOrRefused(t *testing.T) {
	cases := []struct {
		name  string
		found int
		want  schema.Action
		ahead bool
	}{
		{"fresh is created", 0, schema.Create, false},
		{"older is migrated forward", 1, schema.Migrate, false},
		{"current starts", 2, schema.Start, false},
		{"newer is refused", 3, schema.Start, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := schema.Decide("storage/baori.db", tc.found, 2)
			if got != tc.want || errors.Is(err, schema.ErrAhead) != tc.ahead {
				t.Fatalf("found %d gave %v (%v)", tc.found, got, err)
			}
		})
	}
}

func TestAC4TheAheadSentenceNamesTheStoreBothVersionsAndTheWayOut(t *testing.T) {
	_, err := schema.Decide("storage/baori.db", 3, 2)
	want := "the store storage/baori.db is at schema version 3 and this guard knows up to 2, " +
		"so it will not start on it; run the newer guard that wrote it, " +
		"or restore the backup taken before that guard migrated it"
	var ahead *schema.AheadError
	if !errors.As(err, &ahead) || err.Error() != want || ahead.Is(errors.New("other")) {
		t.Fatalf("the sentence is %q", err)
	}
	if got := schema.Behind("orders", 1, 2); got != "the store orders is at schema version 1, migrating it forward to 2" {
		t.Fatalf("the behind sentence is %q", got)
	}
}
