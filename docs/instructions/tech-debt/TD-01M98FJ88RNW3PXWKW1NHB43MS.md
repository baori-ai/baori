---
id: "TD-01M98FJ88RNW3PXWKW1NHB43MS"
title: "A licence clock stepped forward on purpose can still walk ahead"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/learning/licence/runs.go"
found_in:
  change: "01M985KK65DZ04KQKHY6E2M1X5"
  issue: "119"
  stage: null
found_by: "orchestrator"
session: "ced491c8-dfac-443e-af77-bd4ea1f55dbe"
created_at: "2026-12-07T14:47:13.874Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The licence clock trusts each forward step of under 31 days. Someone who can move the system clock forward on purpose, in steps, can walk the kept clock ahead. That makes store-agent licences read as expired early and shifts the daily count's UTC day.

## Why it is not fixed here

It fails closed: a clock walked forward stops store agents sooner and never lets one run longer. Fixing it needs a trusted time source, such as Egret's signed time on each sync reply, which is a contract change.

## Next step

Carry a signed server time on the sync reply and cap the kept clock to it plus a small skew.
