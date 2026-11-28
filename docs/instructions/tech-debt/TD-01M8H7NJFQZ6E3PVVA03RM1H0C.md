---
id: "TD-01M8H7NJFQZ6E3PVVA03RM1H0C"
title: "The first delivery attempt waits for its wake; no inline first send at run end"
kind: "follow-up"
severity: "low"
status: "open"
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
closed_reason: null
---

## What

Change 01M8H38H04P9R43F3F1S7BHCNW (chief ruling INLINE-FIRST-SEND, 28 November 2026) does not send the first attempt
inline at run end: attempt 1 rides the deliver-<run>-1 wake, so the first send waits for the scheduler to fire it.

## Fix

Send attempt 1 from the guard that ended the run, under the delivery lease, falling back to the armed wake when the
send fails or the process stops, without adding a second attempt.
