---
id: "TD-01M6KW9Y2QK28M1Q7K6JYGRNXT"
title: "The guard does not enforce an approval's within, and approvers now read it"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/engine/approval.go"
found_in:
  change: "01M6KQASRX9VZEAGX8FPV87H6R"
  issue: "5"
  stage: "review"
found_by: "paqad-review"
session: "72f62ab0-e813-4109-af29-5acc25450b53"
created_at: "2026-11-04T18:14:26.117Z"
reopened_at: null
issue: null
closed_reason: "The guard now enforces within: the expiry is stored at creation, a one second sweep and any late answer stop the run with approval.expired and 0 sends, and an answer at or after the deadline gets 409. remindAfter and escalateAfter stay unread, carried by their own entry."
---

## What

## What

The guard does not act on an approval's `within`. `runtime/internal/engine/approval.go:238` copies it onto the requested event as a value, and that is its only use in the engine. The store has no expiry field, and no timer stops the run. The plan's `otherwise` reason "no approval within 2 days" never fires; `approval.go:272` reads `otherwise` only for a decline. `remindAfter` and `escalateAfter` are not read by the engine either.

## Why it matters now

Change 01M6KQASRX9VZEAGX8FPV87H6R did not cause the gap, but it widens it. Approvers and auditors now read "within 2 days" in the title and the channel message, and an answer after two days still counts. FR-27 says a reopen "does not touch the expiry", which assumes an expiry that does not exist. D-01M6KQSZ576RY30B53FKXM33K9 did not tell the owner the deadline is unenforced.

## Follow-up

Either enforce `within` in the guard (store the expiry, stop the run when it passes, decide what a reopen does) or tell readers the words state the plan's intent only. The change that found this rules out a guard change, so this needs its own change.
