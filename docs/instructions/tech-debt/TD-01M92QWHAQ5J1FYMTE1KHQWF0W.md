---
id: "TD-01M92QWHAQ5J1FYMTE1KHQWF0W"
title: "The framework CI job runs 15 minutes, unsharded, since its coverage floor cannot be merged from lcov shards"
kind: "debt"
severity: "medium"
status: "closed"
files:
  - ".github/workflows/checks.yml"
  - "scripts/test-workspaces.mjs"
found_in:
  change: "01M92EK0BF0MDCRCG9YAHYWHF3"
  issue: null
  stage: "checks"
found_by: "orchestrator"
session: "86a4d8f4-0e60-47e6-bf80-f15533be6d7a"
created_at: "2026-12-05T09:17:12.859Z"
reopened_at: null
issue: null
closed_reason: "The framework suite runs in 4 shards and scripts/coverage-merge.mjs judges its floor once over all of them, held by test/coverage-merge.test.ts. Checks run 53039142753 of 31 December 2026 passed in full, reused no result, and every job ended within 8 minutes, setup included; the slowest framework shard took 6.6."
---

## What

## What

The framework CI job takes about 15 minutes, over the owner's ruling (2026-12-05) that a CI job over eight minutes runs in parallel shards. The other three slow jobs (tooling, go-race, the Docker proofs' rest round) are sharded with `BAORI_SHARD`; framework is not, because its 95% coverage floor is judged over the whole suite.

## Why it is not sharded yet

Node's `--test-shard` splits the test files cleanly: on 5 December the three shards ran 855, 1279 and 886 tests, the 3020 of the whole run. Their coverage cannot be merged from lcov. Node numbers each branch (`BRDA:line,block,...`) by its place among the branch ranges V8 reported for the file, and a shard that never runs a function reports fewer ranges, so one branch carries different numbers in different shards. Merged by key, the shards read 85.13% of branches and 93.64% of functions against 95.51% and 95.23% for the whole run; lines read 97.05% against 96.91%.

## Fix to consider

Merge the raw V8 coverage of the shards (`NODE_V8_COVERAGE`, keyed by script and byte range) and compute lines, branches and functions as Node does, through the same source maps, then apply the floor in one job; or move the slow end-to-end files of `packages/baori/test` to a suite of their own without a coverage floor, so the covered suite fits in eight minutes. A merge script must give Node's numbers on an unsharded run before it judges anything.

## Built on 31 December 2026

The framework suite runs in 4 shards and the view suite in 2, dealt by the seconds each file took in CI (`scripts/checks/weights.json`). A shard judges no floor: it hands its raw V8 coverage on, and `scripts/coverage-merge.mjs` gives the files of all shards to Node's own coverage report, once, with the flags of the package's own test script. Nothing is counted by code of ours, so a merged run gives Node's numbers; `test/coverage-merge.test.ts` holds that. No file left the floor.

Checks run 53039142753 of 31 December 2026 passed in full and reused no result. Each job of the checks workflow ended within 8 minutes, setup included; the slowest framework shard took 6.6.
