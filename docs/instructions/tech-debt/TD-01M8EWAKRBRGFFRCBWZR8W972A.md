---
id: "TD-01M8EWAKRBRGFFRCBWZR8W972A"
title: "Held test-environment messages are not reached by the subject erase"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "runtime/cmd/guard/phasehwire/parts.go"
  - "runtime/internal/testenv/held.go"
found_in:
  change: "01M8EPHYRGWTM4AB73PHQZGW50"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "2aa68f72-1dc7-45f8-b18b-39cb84a2d1c9"
created_at: "2026-11-27T16:09:59.780Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The test environment's held messages (runtime/internal/testenv, BAORI_HELD_DIR) are not registered with the subject erase (I32, AC-69). A subject erase reaches the run logs and the shadow answers, but not the held mail.

## Why it is not done

The held store seals each message. The subject erase hands each part a salted digest of the subject, never the raw id. The held messages hold the raw address or name, so a part cannot match them without opening each one and comparing against the raw id, which the erase never carries. The store has no index of subject digests.

## Next step

Record a subject digest (the same salted HMAC the erase uses) beside each held message when it is put, then add a testenv SubjectPart that deletes the messages whose recorded digest matches, and register it in phasehwire.RegisterServerStores. Held messages are purged at seven days in any case, so the exposure is bounded.
