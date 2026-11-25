---
id: "TD-01M88GCXZ9Q57DQG6J1SAF66VR"
title: "Scheduler wakes on Lambda always fail: the image's guard runs on --store memory, which guard wake refuses"
kind: "gap"
severity: "high"
status: "open"
files:
  - "runtime/cmd/bootstrap/boot.go"
  - "runtime/cmd/guard/wake.go"
found_in:
  change: "01M87JPD1XPW3XQZ3RT7FQ6ABT"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "88a343cb-466c-464b-b22e-d41e674620e6"
created_at: "2026-11-25T04:46:06.174Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

The Lambda image's bootstrap starts the guard with `serve --store memory` (runtime/cmd/bootstrap/boot.go guardArgs), and
wakeArgs copies that store flag into `guard wake`. `guard wake` always runs under `--wakes eventbridge`
(runtime/cmd/guard/wake.go runWake), and checkWakesStore refuses `--wakes eventbridge` on `--store memory`. So on
today's image every scheduler wake fails as Baori.WakeFailed, the scheduler retries until its policy runs out, and no
scheduled work runs from a wake. The lambdart routing (fix 3 of fix/real-aws-sandbox-faults) is real; the guard end is
not reachable until the image's guard runs on a durable store it shares with serve (the Data API store) and serve arms
wakes under `--wakes eventbridge`. docs/drivers/aws.md says so; AC-23 is met only against a fake WakeFunc.

Done: the Lambda image picks the declared Postgres/Data API store for serve and wake, and an awssandbox test fires one
real EventBridge wake and sees its work run once.
