---
id: "TD-01M8TW69QVJ5ZGG6NPD7S1KQ56"
title: "Set-up page limits key on the TLS front's address and log every refused post"
kind: "debt"
severity: "low"
status: "closed"
files:
  - "runtime/internal/egret/setup/setup.go"
found_in:
  change: "01M8TRY4SAF4KDKFS74KZ3FQS9"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "6972680d-9689-4f2a-957a-38387fe39996"
created_at: "2026-12-02T07:58:31.586Z"
reopened_at: null
issue: null
closed_reason: "Closed in change 01M8TRY4SAF4KDKFS74KZ3FQS9: the set-up page checks the pasted key against the digest first, in constant time, and always takes the right key while the page is open, so callers who share the TLS front's address cannot lock the owner out; only a wrong or malformed paste counts against and is refused by the per-caller and whole page limits. Refused posts are logged as one counted line a minute, by caller and time only, never one line each. Tests: runtime/internal/egret/setup/setup_test.go TestAC11AWrongKeyIsRefusedCountedAndNeverEchoed and TestAC19TheWaitingLineLinksTheOriginAndRefusalsAreCountedAMinute."
---

## What

## What

The set-up page (runtime/internal/egret/setup/setup.go) keys its per-caller limit on r.RemoteAddr (callerOf). The public listener sits behind the server's TLS front, so on a proxied install every caller shares the front's address and the per-caller limit (5 a minute) acts as a second whole-page limit. With the whole-page cap (30 a minute), anyone who can reach the public address can keep the owner from pasting the key while they keep posting. Each POST, including a rate-limited one, also writes one log line, so a flood writes log lines at network rate.

## Why it was left

The spec (AC-11, AC-19) mandates both limits and a log line per attempt; brute force of a 256-bit key is not at risk, only availability before enrolment. The upload routes (chain/limit.go callerOf) share the same RemoteAddr keying.

## Fix

Key callers on a trusted forwarded address when the TLS front is known, and log refused attempts as one counted summary a minute rather than one line each.
