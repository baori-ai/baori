package phasehwire_test

import (
	"context"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/guard/phasehwire"
	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/shadow"
	"github.com/baori-ai/baori/runtime/internal/subjects"
)

// TestTheServerStoresAreRegisteredAndTheBackupsListedOnEveryReceipt registers the run logs and the shadow answers with
// the subject erase, nothing with no setting, and lists the backups with their hold on an erase receipt.
func TestTheServerStoresAreRegisteredAndTheBackupsListedOnEveryReceipt(t *testing.T) {
	if named := phasehwire.RegisterServerStores(func(string) string { return "" }); len(named) != 0 {
		t.Fatalf("with no setting the guard registered %v", named)
	}
	settings := map[string]string{
		"BAORI_RUN_LOG_DIR": t.TempDir(), shadow.DirSetting: t.TempDir(), "BAORI_BACKUP_HOLD_DAYS": "35",
	}
	named := phasehwire.RegisterServerStores(func(name string) string { return settings[name] })
	t.Cleanup(func() {
		subjects.Unregister(phasehwire.RunLogsPart)
		subjects.Unregister(shadow.PartName)
	})
	if !slices.Equal(named, []string{phasehwire.RunLogsPart, shadow.PartName}) {
		t.Fatalf("the guard registered %v", named)
	}
	g := wiredGuard(t)
	receipt, err := g.subjects().EraseWithReceipt(context.Background(), subjects.Asked{Kind: customer, ID: ana},
		subjects.ReceiptOptions{Ref: "req_1", Salt: []byte("salt")})
	if err != nil {
		t.Fatal(err)
	}
	backup := slices.IndexFunc(receipt.StillHeld, func(held contract.EraseReceiptHeldCopyDef) bool {
		return held.Where == "backup" && held.Until != ""
	})
	if backup < 0 {
		t.Fatalf("the receipt lists no backup: %+v", receipt.StillHeld)
	}
}
