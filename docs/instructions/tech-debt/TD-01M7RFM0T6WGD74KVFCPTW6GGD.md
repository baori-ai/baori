---
id: "TD-01M7RFM0T6WGD74KVFCPTW6GGD"
title: "The rules-map test and the rule scripts can time out under full-suite load"
kind: "bug"
severity: "medium"
status: "closed"
files:
  - "scripts/rules.mjs"
  - "test/discovered-rules.test.ts"
found_in:
  change: "01M7R0TJ9CGP5QA38110CP75Q6"
  issue: null
  stage: null
found_by: "orchestrator"
session: "cfedf89c-df15-49cf-8ac5-eeee3895c3ce"
created_at: "2026-11-18T23:24:39.079Z"
reopened_at: null
issue: null
closed_reason: "scripts/rules.mjs runs the scripts through paqad-ai runRuleScriptsAsync with bounded concurrency and a 120 s per-script limit (BAORI_RULES_SCRIPT_TIMEOUT_MS overrides); the AC-32 test carries a matching node:test timeout; proven by test/rules-run-load.test.ts (AC-32, LW-12)."
---

## What

## What happens

`test/discovered-rules.test.ts` "AC-32: the six sharpened rules keep their scripts in the generated map, and npm run rules passes" failed once in a full `npm run test:tap` run on the B7 branch (change b7-pause-stop-and-emergency-stop-01M7R0TJ9CGP5QA38110CP75Q6). Run alone it passes in about 80 seconds, and it passed in the full run before. During the same work, `npm run rules` once timed out on `004-custom-event-names` while six checks ran in parallel, then passed alone.

## Why it matters

The rule scripts each have a 30 second limit. Under full-suite load a script can pass that limit, so the test fails without a code problem, and a red run can hide a real one.

## What would close it

Make the rules run fit under load: raise the per-script limit for the test, run the scripts with less parallel pressure, or make the slow scripts faster. Ruled flaky by Haider on 19 November 2026 (D-01M7REWS815NDHWSDW50KN4DQV).
