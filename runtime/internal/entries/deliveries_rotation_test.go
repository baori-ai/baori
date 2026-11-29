package entries_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/entries"
)

// currentName is the env key of the current secret in the rotation rows, a name and never a value.
const currentName = "ORDERS_HOOK_SECRET"

// rotationNow is the fixed now the rotation rows are read at.
func rotationNow() time.Time { return time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC) }

// @obligation AC-17
func TestAC17AnAddressReadsItsPreviousSecretNameAndWindowFromTheEntries(t *testing.T) {
	data := `{"url":"https://hooks.example/in","secret":"` + currentName + `",` +
		`"previousSecret":"ORDERS_HOOK_SECRET_OLD","previousUntil":"2026-12-05T09:00:00Z"}`
	var got entries.Delivery
	if err := json.Unmarshal([]byte(data), &got); err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	if got.PreviousSecret != "ORDERS_HOOK_SECRET_OLD" || !got.PreviousUntil.Equal(want) {
		t.Errorf("read %+v, want the previous secret name and its window end", got)
	}
}

// @obligation AC-17
func TestAC17AnAddressWithNoPreviousSecretEncodesAsItDidBefore(t *testing.T) {
	address := entries.Delivery{URL: "https://hooks.example/in", Secret: currentName}
	data, _ := json.Marshal(address) //nolint:gosec // the secret field is an env key, never a value
	if string(data) != `{"url":"https://hooks.example/in","secret":"`+currentName+`"}` {
		t.Errorf("encoded %s, want only url and secret", data)
	}
}

// @obligation AC-18
func TestAC18TheWindowIsOpenOneSecondBeforeItsEndAndShutAtItAndAfter(t *testing.T) {
	now := rotationNow()
	rows := []struct {
		name  string
		until time.Time
		open  bool
	}{
		{"one second ahead", now.Add(time.Second), true},
		{"equal to now", now, false},
		{"past", now.Add(-time.Second), false},
		{"exactly thirty days ahead", now.Add(entries.RotationLimit), true},
		{"past thirty days ahead", now.Add(entries.RotationLimit + time.Second), false},
	}
	for _, row := range rows {
		address := entries.Delivery{Secret: currentName, PreviousSecret: currentName + "_OLD", PreviousUntil: row.until}
		if got := address.Rotating(now); got != row.open {
			t.Errorf("%s: rotating %v, want %v", row.name, got, row.open)
		}
	}
}

// @obligation AC-17
func TestAC17AWindowWithNoPreviousSecretNameNeverSignsTwice(t *testing.T) {
	address := entries.Delivery{Secret: currentName, PreviousUntil: rotationNow().Add(time.Hour)}
	if address.Rotating(rotationNow()) {
		t.Error("an address with no previous secret name reads as rotating")
	}
}

// addressDocument is an entries document declaring one address with the extra keys given.
func addressDocument(extra string) []byte {
	return []byte(`{"entries":1,"routes":[],"deliveries":{"orders":{"url":"https://hooks.example/in","secret":"` +
		currentName + `"` + extra + `}}}`)
}

// @obligation AC-17
func TestAC17TheGuardRoutesFromAnAddressNamingBothRotationKeysAndRefusesEitherAlone(t *testing.T) {
	both := `,"previousSecret":"` + currentName + `_OLD","previousUntil":"2026-12-05T09:00:00Z"`
	table, err := entries.Parse(addressDocument(both))
	if err != nil || table.Deliveries["orders"].PreviousSecret != currentName+"_OLD" {
		t.Fatalf("parsing both keys gave %v, %+v, want the previous secret read", err, table)
	}
	lone := []string{`,"previousSecret":"` + currentName + `_OLD"`, `,"previousUntil":"2026-12-05T09:00:00Z"`}
	for _, alone := range lone {
		if _, err := entries.Parse(addressDocument(alone)); !errors.Is(err, entries.ErrInvalid) {
			t.Errorf("%s alone gave %v, want refused", alone, err)
		}
	}
}
