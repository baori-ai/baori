package auditfeed_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/auditfeed"
)

// answered is an audit block of the sync reply with this answer and no events.
func answered(answer string) json.RawMessage {
	raw, _ := json.Marshal(egret.AuditBatch{
		ContractVersion: egret.AuditBatchVersion, Answer: answer, Company: company, Events: []egret.AuditEvent{},
	})
	return raw
}

// @obligation AC-20
// TestAC20AnAsleepAnswerSetsTheSleepNoticeUntilAnAnswerThatIsNot proves the sleep notice the sync path sets: Egret's
// asleep answer sets asleep_at to the time it came, a second asleep answer keeps that time, the notice is kept with
// the confirmation so a restart reports it, and the first answer that is not asleep clears it, on disk too.
func TestAC20AnAsleepAnswerSetsTheSleepNoticeUntilAnAnswerThatIsNot(t *testing.T) {
	keeper := auditfeed.File{Path: filepath.Join(t.TempDir(), auditfeed.KeptFile)}
	now := time.Unix(1795000200, 0)
	clock := func() time.Time { return now }
	feed := auditfeed.New(auditfeed.Options{Ledger: newLedger(), Keeper: keeper, Now: clock})
	feed.Take(context.Background(), answered("asleep"), newSigner(t).sign)
	now = now.Add(time.Hour)
	feed.Take(context.Background(), answered("asleep"), newSigner(t).sign)
	if feed.AsleepAt() != 1795000200 {
		t.Fatalf("asleep_at is %d, want the time of the first asleep answer", feed.AsleepAt())
	}
	restarted := auditfeed.New(auditfeed.Options{Ledger: newLedger(), Keeper: keeper, Now: clock})
	if restarted.AsleepAt() != 1795000200 {
		t.Fatalf("after a restart asleep_at is %d", restarted.AsleepAt())
	}
	restarted.Take(context.Background(), answered("empty"), newSigner(t).sign)
	again := auditfeed.New(auditfeed.Options{Keeper: keeper})
	if restarted.AsleepAt() != 0 || again.AsleepAt() != 0 {
		t.Fatalf("an empty answer left asleep_at %d, kept %d", restarted.AsleepAt(), again.AsleepAt())
	}
}

// @obligation AC-20
// TestAC20TheSleepNoticeNeedsNoSettingsDatabaseAndARefusedBatchLeavesIt proves a feed with no ledger still takes the
// sleep notice, and a batch refused by its checks leaves the notice as it was.
func TestAC20TheSleepNoticeNeedsNoSettingsDatabaseAndARefusedBatchLeavesIt(t *testing.T) {
	feed := auditfeed.New(auditfeed.Options{Company: company, Now: func() time.Time { return time.Unix(1700, 0) }})
	feed.Take(context.Background(), answered("asleep"), nil)
	var other egret.AuditBatch
	_ = json.Unmarshal(answered("empty"), &other)
	other.ContractVersion = "egret.audit.batch.v2"
	raw, _ := json.Marshal(other)
	feed.Take(context.Background(), raw, nil)
	if feed.AsleepAt() != 1700 || feed.Confirmation() != nil {
		t.Fatalf("asleep_at %d, answer %+v", feed.AsleepAt(), feed.Confirmation())
	}
}
