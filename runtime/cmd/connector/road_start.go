package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/erase"
	"github.com/baori-ai/baori/runtime/internal/egret/pages"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
	"github.com/baori-ai/baori/runtime/internal/egret/sources"
	"github.com/baori-ai/baori/runtime/internal/runlog"
)

// firstDigestPattern is the form of BAORI_TRUST_POLICY_DIGEST: one sha256 digest in lowercase hex.
var firstDigestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// firstDigestOf reads the first policy digest setting. Unset is allowed and refuses every first policy upload; a value
// that is not a sha256 digest stops the connector, so a typo never reads as no setting.
func firstDigestOf(env func(string) string) (string, error) {
	digest := env(trustDigestSetting)
	if digest == "" || firstDigestPattern.MatchString(digest) {
		return digest, nil
	}
	return "", fmt.Errorf("set %s to the first trust policy's digest, sha256: and 64 lowercase hex characters",
		trustDigestSetting)
}

// atStart sets the page brand and drops the plain source copies an older build kept. A copy that cannot be dropped
// is logged and the connector starts anyway.
func (w wiring) atStart(env func(string) string, parts chainParts) {
	pages.Configure(pages.Options{Brand: env(brandSetting), Log: w.logger()})
	if err := parts.builder.DropUnpacked(); err != nil {
		_, _ = fmt.Fprintln(w.log, "connector: dropping the plain source copies of older builds:", err)
	}
}

// runLogOf opens the run log the guard writes and the spent read nonces. With no folder set none is served.
func (w wiring) runLogOf(env func(string) string, dir string, r *roadParts) {
	folder := env(runLogSetting)
	if folder == "" {
		_, _ = fmt.Fprintf(w.log, "connector: %s is unset, so no run log is served\n", runLogSetting)
		return
	}
	r.runLogs = &runlog.Store{Dir: folder, Now: w.clock.Now}
	r.nonces = &runlog.Nonces{Path: filepath.Join(dir, runLogNoncesFile), Now: w.clock.Now}
}

// mountRunLog mounts the signed run log read when a run log folder is set.
func (w wiring) mountRunLog(mux *http.ServeMux, p chainParts, r *roadParts, environment string) {
	if r.runLogs == nil {
		return
	}
	mux.Handle(chain.RunLogPattern, runlog.NewReadHandler(runlog.ReadOptions{
		Store: r.runLogs, Policies: p.policies, Environment: environment, Nonces: r.nonces, Audit: p.audit,
		Now: w.clock.Now, Limiter: chain.NewLimiter(w.clock),
	}))
}

// logger is the connector's structured log on its log writer.
func (w wiring) logger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(w.log, nil))
}

// The erase settings of this server (I21, I32).
const (
	// eraseSaltSetting is the secret the erase receipts fingerprint a case or subject with; it never leaves the
	// server. Unset, every erase is refused with erase-not-ready, so a receipt can never name the person.
	eraseSaltSetting = "BAORI_ERASE_SALT"
	// releaseHoldSetting is how many days a kept signed release may still hold an erased case or subject; 90 unset.
	releaseHoldSetting = "BAORI_RELEASE_HOLD_DAYS"
	// backupHoldSetting is how many days the operator's backups keep data; unset, the receipt lists no backup.
	backupHoldSetting = "BAORI_BACKUP_HOLD_DAYS"
	// guardKeySetting is the guard API key the connector reads observed state with; a subject erase needs it to hold
	// operator, as the guard's subject erase needs full access.
	guardKeySetting = "BAORI_GUARD_API_KEY"
	// eraseRecordsFile is the file under the connector folder the erase receipts and used nonces live in.
	eraseRecordsFile = "erase-records.json"
	// defaultReleaseHoldDays is how long a kept signed release holds data when the setting is unset.
	defaultReleaseHoldDays = 90
)

// eraseParts are the erase route's parts on this server: the salt, the records, the guard's subject registry, the files
// it erases and how long the copies it cannot reach still hold them.
type eraseParts struct {
	salt        []byte
	records     *erase.Records
	subjects    erase.Subjects
	parts       []erase.Part
	releaseDays int
	backupDays  int
}

// eraseOf reads the erase settings. A subject erase reaches every store the guard's subject registry holds (memory,
// runs, knowledge, entry versions, learning cases, the Brain picture, knowledge homes, run logs, shadow answers and
// every registered store) through the guard at BAORI_GUARD_URL with BAORI_GUARD_API_KEY, then the people documents and
// the run logs here. A hold setting that is not a whole number of days stops the connector, so a typo never reads as
// no backups.
func (w wiring) eraseOf(env func(string) string, dir string, r *roadParts) error {
	releaseDays, err := daysOf(env, releaseHoldSetting, defaultReleaseHoldDays)
	if err != nil {
		return err
	}
	backupDays, err := daysOf(env, backupHoldSetting, 0)
	if err != nil {
		return err
	}
	parts := []erase.Part{erase.People{PartName: "people_documents", Dir: filepath.Join(dir, "people")}}
	if folder := env(runLogSetting); folder != "" {
		parts = append(parts, erase.Files{PartName: "run_logs", Dir: folder})
	}
	r.erase = &eraseParts{
		salt:     []byte(egret.Secret(env, eraseSaltSetting)),
		records:  &erase.Records{Path: filepath.Join(dir, eraseRecordsFile)},
		subjects: erase.Guard{Base: or(env("BAORI_GUARD_URL"), defaultGuard), Key: egret.Secret(env, guardKeySetting)},
		parts:    parts, releaseDays: releaseDays, backupDays: backupDays,
	}
	if len(r.erase.salt) == 0 {
		_, _ = fmt.Fprintf(w.log, "connector: %s is unset, so every erase request is refused\n", eraseSaltSetting)
	}
	return nil
}

// daysOf reads a whole number of days, or the default when unset.
func daysOf(env func(string) string, setting string, unset int) (int, error) {
	value := env(setting)
	if value == "" {
		return unset, nil
	}
	days, err := strconv.Atoi(value)
	if err != nil || days < 0 || days > 3650 {
		return 0, fmt.Errorf("set %s to a whole number of days from 0 to 3650", setting)
	}
	return days, nil
}

// mountErase mounts the signed erase route on both its patterns.
func (w wiring) mountErase(mux *http.ServeMux, p chainParts, r *roadParts, approved seams.ApprovedReleases,
	environment string,
) {
	holders := []erase.Holder{keptReleases{approved: approved, days: r.erase.releaseDays}}
	if r.erase.backupDays > 0 {
		holders = append(holders, heldFor{where: "backup", days: r.erase.backupDays})
	}
	handler := erase.NewHandler(erase.Options{
		Policies: p.policies, Environment: environment, Salt: r.erase.salt, Subjects: r.erase.subjects,
		Parts: r.erase.parts, Holders: holders,
		Records: r.erase.records, Audit: p.audit, Now: w.clock.Now, Limiter: chain.NewLimiter(w.clock),
	})
	for _, pattern := range erase.Patterns() {
		mux.Handle(pattern, handler)
	}
}

// keptReleases lists one signed release copy while a release a rollback may go back to is kept for the environment.
type keptReleases struct {
	approved seams.ApprovedReleases
	days     int
}

func (k keptReleases) Held(ctx context.Context, target erase.Target, at time.Time) ([]contract.EraseReceiptHeldCopyDef,
	error,
) {
	kept, err := k.approved.Last(ctx, target.Environment, sources.DefaultRollbackKeep)
	if err != nil || len(kept) == 0 {
		return []contract.EraseReceiptHeldCopyDef{}, err
	}
	return heldFor{where: "signed_release", days: k.days}.Held(ctx, target, at)
}

// heldFor lists one copy held for a number of days from now.
type heldFor struct {
	where string
	days  int
}

func (h heldFor) Held(_ context.Context, _ erase.Target, at time.Time) ([]contract.EraseReceiptHeldCopyDef, error) {
	until := at.UTC().AddDate(0, 0, h.days).Format(time.RFC3339)
	return []contract.EraseReceiptHeldCopyDef{{Where: h.where, Until: contract.UtcTime(until)}}, nil
}
