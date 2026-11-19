---
id: "TD-01M7SKV3FRM4PESKN45YXF6ZA1"
title: "Run folders hold only INDEX.md: working files and the secret proof are left out"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/runfolder/indexer.go"
found_in:
  change: "01M7SDBKYCKCMDCRE2N459BAF0"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "a3408c4e-29f6-489c-a98a-26cbfeb1a09e"
created_at: "2026-11-19T09:57:39.908Z"
reopened_at: null
issue: null
closed_reason: "Built in b20-04: the guard writes loop item results per batch and step outputs over 64 KiB, sealed under the run input key, keeps NOTES.md through PUT /api/runs/<id>/notes, withholds every secret the reader read, and test/run-folder-acceptance.test.ts proves it."
---

## What

B20 (section 7) ships the run folder seam and INDEX.md regenerated from the run database. Left out: the guard does not yet write working files into runs/<run-id>/ (loop item results per checkpoint batch, step outputs over 64 KiB, NOTES.md, per Q-B20-b D-01M7SKGN4ZV601115HW15VVE5A), with personal fields sealed as run inputs are, nor the acceptance 8 proof that a secret read through the secrets reader never reaches the folder (b20-04).
