---
id: "TD-01M7Q6DFAMWHV6TAGFDTZHC9VY"
title: "A guard wake killed mid-run leaves the run running, so its schedule records Overlap until serve starts"
kind: "gap"
severity: "low"
status: "closed"
files:
  - "runtime/cmd/guard/store.go"
  - "runtime/internal/server/schedule.go"
found_in:
  change: "01M7Q30BH1NRF4DB1YE7SKVAWK"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "54fd3b33-3a71-4d54-8c2f-a2d80a89245e"
created_at: "2026-11-18T11:24:32.951Z"
reopened_at: null
issue: null
closed_reason: "Change 01M7Q85NN9S2J65NVHKXS7M45C: every guard start, serve and wake resumes a running run whose lease lapsed from its record; proven by TestAC119ARunFoundRunningAtStartIsResumedFromItsRecordNotInterrupted and TestAC119ARunFoundRunningWithNoDriveIsResumedFromItsRecord."
---

## What

## What

guard wake skips markInterrupted (cmd/guard/store.go:193), rightly, as serve may be driving runs. But when a wake process is killed mid-run (Lambda 15 minute ceiling, task stop) with serve stopped, the run stays running in the store. Scheduled.StillGoing (internal/server/schedule.go:79) reads running, waiting and parked runs from the store, so every later slot of that schedule records Overlap until a serve start marks the run interrupted.

## Fix

Give a run started by guard wake a heartbeat or lease in the store, and let a later wake (or the daily sweep) mark a run whose lease lapsed as interrupted.
