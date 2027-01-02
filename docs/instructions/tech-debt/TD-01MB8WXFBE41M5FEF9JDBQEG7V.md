---
id: "TD-01MB8WXFBE41M5FEF9JDBQEG7V"
title: "A step inside a loop can read not run in the picture after its items ran"
kind: "bug"
severity: "low"
status: "open"
files:
  - "packages/view/src/diagram/words.ts"
found_in:
  change: "01MB879AMNYRFANMV0HW81BQHZ"
  issue: "199"
  stage: "development"
found_by: "paqad-development"
session: "7ca487cc-502d-4921-b4d9-552e017b8927"
created_at: "2027-01-01T15:11:56.720Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What is wrong

A step inside a loop can read "not run" in the picture after its items ran. The state of a step of an item is kept under the path of that item, and the drawing looks the step up under its own path in the plan, finds nothing and shows `idle`, which `packages/view/src/diagram/words.ts` words as "not run".

It is older than change 01MB879AMNYRFANMV0HW81BQHZ. Since that change the Nightly report of Acme Shop is the one loop example to copy, so more people meet it. The step count is right: it counts a loop once.

## Fix

Draw a step inside a loop with the state of its items, such as "5 of 5 done", or leave the word out for such a step.
