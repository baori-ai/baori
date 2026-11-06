---
id: "TD-01M6PV79ENG93J52MKK1DERKV2"
title: "baori dev outlives a parent that dies without a signal reaching it"
kind: "gap"
severity: "low"
status: "open"
files:
  - "docs/modules/framework/features/cli/technical.md"
  - "packages/baori/src/cli/guard-process.ts"
found_in:
  change: "01M6PK1RMJMKXPXG5DJE1J9EYT"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "4190822f-71a1-48f8-a070-73b2810f16b5"
created_at: "2026-11-05T21:53:14.170Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

INV-6 of change 01M6PK1RMJMKXPXG5DJE1J9EYT names one limit, SIGKILL of the CLI. A second exists: npm forwards only SIGINT and SIGTERM (`forwardedSignals` in npm's `@npmcli/run-script/lib/signal-manager.js`), so a SIGHUP sent to the `npm run dev` process alone ends npm and leaves dev, the guard and the sealed child running. A closing terminal signals the whole foreground group, so that path is fine. `docs/modules/framework/features/cli/technical.md` names this limit; `packages/baori/api.md` and `packages/baori/README.md` name only SIGKILL.

Both limits share one cause: nothing ends the guard or dev when the parent is gone without a signal reaching dev. Settle with the prebuilt guard packaging: a guard that stops when its stdin pipe from dev closes would close the SIGKILL limit, and the docs should name both limits in one place.
