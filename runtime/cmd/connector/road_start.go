package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"regexp"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/pages"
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
