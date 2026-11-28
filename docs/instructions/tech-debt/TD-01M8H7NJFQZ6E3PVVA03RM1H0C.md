---
id: "TD-01M8H7NJFQZ6E3PVVA03RM1H0C"
title: "The first delivery attempt waits for its wake; no inline first send at run end"
kind: "follow-up"
severity: "low"
status: "closed"
files:
  - "runtime/internal/delivery/outbox.go"
found_in:
  change: "01M8H38H04P9R43F3F1S7BHCNW"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "7ce4de06-d417-4eea-9dfb-aea80fc3edb4"
created_at: "2026-11-28T14:06:42.123Z"
reopened_at: null
issue: null
closed_reason: "Closed by change 01M8HT3D7RWRDKE506V8H6E9JV. With Options.Inline on and at least split.LowTime left, the outbox arms deliver-<run>-1 one lease later and sends attempt 1 at once after the run end write, under the delivery lease and the same claim a wake makes (runtime/internal/delivery/inline.go); a delivered attempt is written sent and the wake sends nothing, a failed or interrupted one is left to the wake. Delivery stays at least once: a stop after the receiver took attempt 1 and before the write lets the wake send attempt 1 again under the same Baori-Delivery id. Tests: TestAC23*, TestAC24* in runtime/internal/delivery/inline_test.go and test/delivery-followups-go-acceptance.test.ts."
---

## What

Change 01M8H38H04P9R43F3F1S7BHCNW (chief ruling INLINE-FIRST-SEND, 28 November 2026) does not send the first attempt
inline at run end: attempt 1 rides the deliver-<run>-1 wake, so the first send waits for the scheduler to fire it.

## Fix

Send attempt 1 from the guard that ended the run, under the delivery lease, falling back to the armed wake when the
send fails or the process stops, without adding a second attempt.
