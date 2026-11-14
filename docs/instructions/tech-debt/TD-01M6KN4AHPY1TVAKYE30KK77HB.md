---
id: "TD-01M6KN4AHPY1TVAKYE30KK77HB"
title: "npm run knip fails on the root test:tap script and the paqad-ai binary"
kind: "debt"
severity: "medium"
status: "closed"
files:
  - "knip.json"
  - "package.json"
  - "packages/view/package.json"
found_in:
  change: "01M6KHPKVJMJV8DGJH9626JXXV"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "0af1cc99-9f87-4604-860b-168919d34330"
created_at: "2026-11-04T16:09:02.245Z"
reopened_at: null
issue: null
closed_reason: "npm run knip exits 0 and joins the AC-23 gate list in test/refund-acceptance.test.ts (hardening sweep 2, FR-22). Tests: AC-37 in test/hardening-sweep-2-gates.test.ts and AC-23 in test/refund-acceptance.test.ts."
---

## What

## What

`npm run knip` exits 1. It reports `tap` from the root `test:tap` script as an unresolved import, and the `paqad-ai` binary the tests call, which no manifest lists. The living view change ended the two findings in packages/view.

## Why it matters

AC-23 of the refund agent change says knip passes. It cannot while these stand, so nothing guards dead code until they are fixed.

## Fix

Fix or ignore the two items in knip.json, then add knip to the AC-23 command list in test/refund-acceptance.test.ts.

## Resolution

`npm run knip` exits 0. The 42 exports and types no other file read are plain declarations now. `knip.json` lists `ffmpeg` and `paqad-ai` under `ignoreBinaries` beside `go`, takes `tap` as an unresolved name it may skip (`ignoreUnresolved`), since `--test-reporter=tap` names Node's built-in reporter, drops the acme-shop entry pattern `app/agents/*/*.ts` that matched nothing, ignores as dependencies `@baori/connector-slack` and `@baori/model-anthropic`, which baori finds by name in acme-shop's `package.json`, and points its lefthook plugin at `lefthook.yml` and `.githooks/lefthook-run`. Its `ignore` list still holds only the generated `packages/contract/src/types.ts` (RL-8d62). knip joins the gate list of `AC-23: typecheck, lint, format, duplicates and knip pass` in `test/refund-acceptance.test.ts`. The named test is `AC-37: given the repository after the fix, when npm run knip runs, then it exits zero, and it is listed among the gate commands in test/refund-acceptance.test.ts` in `test/hardening-sweep-2-gates.test.ts`.
