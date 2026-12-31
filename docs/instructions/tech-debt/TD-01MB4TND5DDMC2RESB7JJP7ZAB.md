---
id: "TD-01MB4TND5DDMC2RESB7JJP7ZAB"
title: "A failed run cannot be resumed from its failed step after a fix"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "docs/requirements.md"
  - "runtime/internal/server/server.go"
found_in:
  change: "01MB37BD0HW1KNX762YG2NNEKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "8999002a-ace6-41fe-855f-2c75d5ae4d18"
created_at: "2026-12-31T01:15:37.457Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What is wrong

`docs/requirements.md` section 5.4 said that after a fix a run resumes from its failed step. No door does that. The guard has no route for it and the command line has no command. Only a run that a crash or a pause interrupted goes on, and a parked run after an answer of a person. A run that failed or stopped stays ended, and its work is done again by a new run.

## Why after launch

A resume after a fix runs new code on results the old code made. That needs a rule for which release the rest of the run belongs to and for writes that were already sent. Nobody loses a write today: a done write is never sent again, and `.orHandOver` tells a team of a failed step.

## What would close it

One signed request, for a person only, that starts an ended run again at its failed step on a named release, with a test that no earlier step and no earlier write runs twice.
