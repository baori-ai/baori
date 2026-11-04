---
id: "TD-01M6JPV93J5MC05EAAKVW1H7AW"
title: "Numbers held as text compare through float64, so a raise below its precision passes"
kind: "debt"
severity: "low"
status: "open"
files:
  - "runtime/internal/store/memory/approval.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T07:19:48.584Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

`decimal` (runtime/internal/store/memory/approval.go:147) compares text through float64, so a raise smaller than float precision passes and the text is sent as written. Probed on cec06e5, both accepted and sent: `140.00` to `140.00000000000000001`, `9007199254740992` to `9007199254740993`.

## Why it is deferred

No raise of a cent can pass until amounts reach about 90 trillion, so no real refund is affected. A number proper already has this limit through JSON.

## Follow-up

Compare the text with `math/big.Rat` after the plain-decimal check. That is about three lines.
