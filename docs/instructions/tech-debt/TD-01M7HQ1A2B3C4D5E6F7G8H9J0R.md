---
id: "TD-01M7HQ1A2B3C4D5E6F7G8H9J0R"
title: "IMAP search values and credentials outside ASCII are refused"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/connector/mail/imap_parse.go"
found_in:
  change: "01M7FNVXX9PZ0JY5V5HEAVN32H"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "88ee14d9-86a6-4e6d-a53d-685cbcb7466a"
created_at: "2026-11-15T19:00:00.000Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

The minimal IMAP client writes search values, the username and the password as quoted strings, which are 7-bit, and refuses a value with a character outside ASCII with a stated failure. A search for a name with an accent, or a password with one, cannot be made.

Fix: Send such a value as a synchronizing literal with CHARSET UTF-8 on SEARCH, waiting for the continuation, and keep the literal capped.
