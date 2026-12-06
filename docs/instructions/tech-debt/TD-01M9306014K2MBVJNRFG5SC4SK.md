---
id: "TD-01M9306014K2MBVJNRFG5SC4SK"
title: "The approval-load p95 proof can exceed 50 ms on a GitHub-hosted runner with no code change"
kind: "debt"
severity: "low"
status: "closed"
files:
  - "runtime/internal/server/load_test.go"
  - "test/guard-load-acceptance.test.ts"
found_in:
  change: null
  issue: null
  stage: null
found_by: "orchestrator"
session: "86a4d8f4-0e60-47e6-bf80-f15533be6d7a"
created_at: "2026-12-05T11:42:11.432Z"
reopened_at: null
issue: null
closed_reason: "Owner ruling 2026-12-06: a separate CI limit. The proof keeps 50 ms on laptops and uses 120 ms on GitHub-hosted runners, in test/guard-load-acceptance.test.ts."
---

## What

## What

`TestNFR1NFR4ApprovalAnswersUnderConcurrentLoadOnTheEmbeddedStoreAreAcknowledgedWithinTheP95`, run by `test/guard-load-acceptance.test.ts` (AC-17, NFR-1, NFR-4) with 1000 runs, 8 answerers and a 50 ms p95, measured 80.05 ms on a GitHub-hosted runner at 0486b82b (tooling shard 4, run 47513478638). It passed on the same kind of runner at a5a48922 and b5bf0922, and nothing in between changed the guard's approval path.

## Why it matters

A wall-clock p95 on a shared hosted runner varies with the neighbours on its host, so the gate can turn red on a change that touched nothing it measures.

## Fix to consider

Keep the 50 ms requirement and make the measurement steadier: answer on a warmed store and judge the best of two passes, or run the load proof on a dedicated runner, or state a separate CI threshold beside the laptop one, as the scale proof already states 200 items in CI. Each needs the owner's ruling, since it changes how NFR-4 is proven.

## Measured on 5 December 2026

On the maintainer's Mac with the machine idle, three runs each: this branch 27.2, 28.0 and 27.3 ms at p95, main 26.8, 28.0 and 27.3 ms. No regression. On GitHub-hosted runners the same proof read 80.0 and 80.6 ms at 0486b82b and passed at a5a48922 and b5bf0922, so the hosted runner's hardware decides it. The tooling suite ran in CI for the first time in pull request 102; before that this proof only ran on laptops.
