---
id: "TD-01M77BT4DY074J38HPQNFTNVYM"
title: "golangci-lint findings in the L9 channel code and tests"
kind: "debt"
severity: "low"
status: "closed"
files: []
found_in:
  change: "01M778JVM53HGXA10T5MRD83RG"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "c0aee51e-6903-4ec4-9444-a380e68c7661"
created_at: "2026-11-12T07:50:59.752Z"
reopened_at: null
issue: null
closed_reason: "npm run lint:go reports 0 issues: repeated strings are constants, long lines are wrapped, slack.Message and slack.Modal return a map, sentinels have plain names, and the long functions are split."
---

## What

## What

The Go lint config flags the new channel code and tests: goconst on repeated test strings, lll on long test lines, revive unexported-return on slack.Message and slack.Modal, gocyclo on two tests, gosec G101 on the sentinel test constants and funlen on cmd/guard wire. npm run lint:go is not part of the acceptance gate; these should be cleaned in one pass.
