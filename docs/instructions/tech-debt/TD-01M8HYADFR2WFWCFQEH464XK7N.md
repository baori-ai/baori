---
id: "TD-01M8HYADFR2WFWCFQEH464XK7N"
title: "Branches with a gate, write, slow tool, AI step, approval, wait or waitFor stay in the group's invocation"
kind: "follow-up"
severity: "low"
status: "open"
files:
  - "runtime/internal/engine/branches.go"
found_in:
  change: "01M8HT3D7RWRDKE506V8H6E9JV"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ea526ba5-460c-4bac-9a5e-16bb6df49599"
created_at: "2026-11-28T20:42:33.809Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

On Lambda, only branches made of read tools, code, notify, memory, knowledge and nested sequences go to their own invocation (change 01M8HT3D7RWRDKE506V8H6E9JV, ruling OQ-A). A branch with a gate holder, a write tool, a slow tool, an AI step, research, an approval, a wait or a waitFor stays in the group's invocation, because it can pause the run for a person or an outside answer and a branch invocation does not own the run record. A group of those branches gets no fan-out and still shares one invocation's 15 minutes.

Today's behaviour is pinned by `TestAC14AGateHolderIsNotCancelledByABranchThatFailedAway` in `runtime/internal/engine/branch_invocation_test.go`, which keeps a gate holder in the parent, and by `TestAC12OneBranchStaysSixteenGoAwayAndTheSeventeenthRunsInTheParent` in the same file.

## Fix

Let a branch own its pause: save a paused branch under its own lease and let the approval, wait or event wake it, then move AI and write branches out too.
