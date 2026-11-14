---
id: "TD-01M6H4M77A5FG8GSRTKG223MGZ"
title: "test:go runs without -race and coverage floor (RL-f26f)"
kind: "debt"
severity: "medium"
status: "closed"
files:
  - "package.json"
found_in:
  change: "01M6GZDJMFCR8N3AZCWZVSY2WP"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "e495da16-f37b-42b4-9444-c1174ed0dd02"
created_at: "2026-11-03T16:42:08.486Z"
reopened_at: null
issue: null
closed_reason: "npm run test:go runs go test -race -covermode=atomic -coverprofile=coverage.out ./... from runtime/, then scripts/go-coverage-floor.mjs, which holds every Go package to the one 95% floor, names each package below it and leaves out only generated files, examples, scripts and Go main() functions. Offline, the Postgres store package reaches 100% through an in-memory server at the database/sql driver boundary, and the store, memory and knowledge conformance harnesses reach 95% or more by running on drivers that break each call (hardening sweep 2, FR-21). Tests: test/go-coverage-floor.test.ts, test/hardening-sweep-2-gates.test.ts AC-36 and TD-01M6H4M77A."
---

## What

Pre-existing. Root package.json:23 script test:go runs `cd runtime && go test ./...` without -race (RL-f26f) and without the coverage floor (RL-0b2d, see docs/rules-analysis.md:53). Fix: `go test -race -covermode=atomic -coverprofile=... ./...` with the 95% gate. The SDK change only edited the build script line of package.json.
