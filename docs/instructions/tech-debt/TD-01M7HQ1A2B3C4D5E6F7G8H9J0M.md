---
id: "TD-01M7HQ1A2B3C4D5E6F7G8H9J0M"
title: "A leftover examples/tmp-calendar directory sits in the working tree"
kind: "debt"
severity: "low"
status: "open"
files:
  - "test/connection-sign-in-demo.test.ts"
found_in:
  change: "01M7FNVXX9PZ0JY5V5HEAVN32H"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "88ee14d9-86a6-4e6d-a53d-685cbcb7466a"
created_at: "2026-11-15T16:00:00.000Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

An interrupted run of the two-person demo leaves an examples/tmp-calendar-* copy of the fixture project in the working tree. It is not tracked, baori doctor does not list it and the PR does not ship it, but it can confuse a reader. Filed by FR-54, not removed in passing.

Fix: Make the demo clean up a copy left by an earlier run before it starts, or make its copy in the system temp folder.
