---
id: "TD-01M7HQ1A2B3C4D5E6F7G8H9J0S"
title: "A Postgres write statement with no parameters goes over the simple protocol"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/connector/statements/run.go"
found_in:
  change: "01M7FNVXX9PZ0JY5V5HEAVN32H"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "88ee14d9-86a6-4e6d-a53d-685cbcb7466a"
created_at: "2026-11-15T21:00:00.000Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

pgx sends a command with no arguments over the simple query protocol, which accepts several commands in one string. A write statement that declares no parameters and no columns therefore relies only on the build's one-command check, not also on the extended protocol's one-statement Parse. Its SQL is fixed at build and holds no value from a run, so nothing an agent sends reaches it.

Fix: Send a parameterless write through the extended protocol too, for example by a raw pgx connection with QueryExecModeExec and a describe step, and prove at the wire that a second command is refused.
