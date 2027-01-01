---
id: "TD-01MB53RSTPA4713BQEGGMH52AV"
title: "A source lost with a half written coverage file is not noticed"
kind: "gap"
severity: "low"
status: "open"
files:
  - "scripts/coverage/raw.mjs"
found_in:
  change: "01MB37BD0HW1KNX762YG2NNEKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "8999002a-ace6-41fe-855f-2c75d5ae4d18"
created_at: "2026-12-31T03:54:45.913Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

`readRaw` in `scripts/coverage/raw.mjs` leaves out a half written coverage file and fails only when that file names a source no other process loaded. A file cut off before it names such a source is left out in silence. The source is then absent from the report, and the floor for each file does not judge a file that is not in the report.

Found by reading in the early review of TypeScript (minor 6, AC-145).

## Why it is not fixed now

It needs a killed process, a source that only this process loaded, and a cut before its name. The total floor still sees most of it. The plain fix, comparing the files under `src` with the report, needs a kept list of the files that hold types only, which every new such file would have to join.

## Fix

Compare the files under `src` that compile to some code with those in the merged report, and name the missing ones. The compiled output says which files are types only, so no list is needed.
