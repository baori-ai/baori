---
id: "TD-01M7QCASWN89DSES1BGXBVFCCG"
title: "RL-0671: a passed slow tool ticket deadline is only refused at the ticket and the run stays waiting"
kind: "follow-up"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/engine/slowtool/slowtool.go"
  - "runtime/internal/tickets/handler.go"
found_in:
  change: "01M7Q85NN9S2J65NVHKXS7M45C"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "b807971f-a89e-4601-a61d-351cbb6aea80"
created_at: "2026-11-18T13:07:56.919Z"
reopened_at: null
issue: null
closed_reason: "B4 built in change 01M7QMPE7T95E5BDSNV88HZCXK: a passed ticket deadline fails the step at its deadline wake or the sweep, and the line retries, hands over or fails the run with ticket_expired"
---

## What

## What

RL-0671, B4 of docs/design/remaining-build.md. A slow tool's ticket deadline is only refused at the ticket: an answer posted after it gets 410 ticket_expired, and the run stays waiting. Nothing fires at the deadline, so the step does not retry, ask a person or fail as the flow declared, and the run waits until someone stops it. Pinned by the engine test TestTD01M7QCASWN89DSES1BGXBVFCCGAPassedTicketDeadlineIsRefusedAndTheRunStaysWaiting.

## Fix

B4: arm a wake at the ticket deadline (inside loop or eventbridge, as approvals do) that ends the waiting step with the declared outcome: retry the call, ask, or fail with ticket_expired.
