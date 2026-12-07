---
id: "TD-01M98FP89J9XQJHK6ENPQG6MF1"
title: "A set-back licence clock loses the guard's downtime on each restart"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/learning/licence/runs.go"
found_in:
  change: "01M985KK65DZ04KQKHY6E2M1X5"
  issue: "119"
  stage: "review"
found_by: "paqad-review"
session: "ced491c8-dfac-443e-af77-bd4ea1f55dbe"
created_at: "2026-12-07T14:49:24.931Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The licence clock times a set-back system clock on the process's monotonic clock (runs.go Now, default case). That time is lost when the guard restarts: a new Clock loads the time kept in `.clock` (written at most every keepEvery, one minute) and goes on from there. While the system clock stays set back, every stop of the guard therefore adds its downtime (plus up to a minute) to the life of the store-agent licence held. A 30-day licence then lasts 30 days of guard running time, not 30 wall days.

Since round 2, Vouch moves the anchor at most to the latest time the clock gave (earlier(issued, c.seen)), so a newer signed licence no longer pulls a lagging clock forward to its issue time. On such a server a newer licence reads "starts later" until the guard has run off the lag.

## Why it is not fixed here

It needs the guard to run for the extra time and the system clock to be set back on purpose. Fixing it needs a trusted time that survives a restart: Egret's signed time on each sync reply (see TD-01M98FJ88RNW3PXWKW1NHB43MS), or letting Vouch raise the clock to a signed issue time minus a small skew.

## Next step

When the signed server time lands on the sync reply, raise the clock and anchor to it on each reply, and add a test that restarts a set-back clock after downtime.
