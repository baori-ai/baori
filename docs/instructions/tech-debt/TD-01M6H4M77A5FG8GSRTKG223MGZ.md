---
id: "TD-01M6H4M77A5FG8GSRTKG223MGZ"
title: "test:go runs without -race and coverage floor (RL-f26f)"
kind: "debt"
severity: "medium"
status: "open"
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
closed_reason: null
---

## What

Pre-existing. Root package.json:23 script test:go runs `cd runtime && go test ./...` without -race (RL-f26f) and without the coverage floor (RL-0b2d, see docs/rules-analysis.md:53). Fix: `go test -race -covermode=atomic -coverprofile=... ./...` with the 95% gate. The SDK change only edited the build script line of package.json.
