---
id: "TD-01MBAT8DAWKXGTVSDS2HDAKXHE"
title: "No command removes a person's passkey from a server, and a removal by hand writes no audit line"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/egret/passkey/store.go"
found_in:
  change: "01MBAK4H6081B7KD1MWRY3CNR5"
  issue: null
  stage: "review"
found_by: "paqad-documentation-sync"
session: "64ab87ed-4d65-471e-8965-4e7609366917"
created_at: "2027-01-02T09:03:58.240Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What is wrong

A person has one passkey on a server. To take it away, the server owner deletes `passkeys/<PERSON ID>.json` in the connector folder by hand, as `docs/drivers/server.md` says. No command does it, and the removal writes no audit line, so the connector log does not show who removed whose passkey, or that one was removed. The connector image has no shell, so in a container it takes a helper container.

## Why it stays

The owner said that Baori is not used anywhere yet, so this change builds no command (D-01MBANHY5A77WJJMFFFY0330J9). `TestAC14ANewCodeEnrolsAfterThePasskeyFileIsDeleted` proves that the step by hand works without a restart.

## Fix

Add a server command beside `passkey:code` that removes the passkey of one person, refuses a person who has none and writes one audit line with the person.
