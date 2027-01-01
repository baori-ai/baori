---
id: "TD-01MB44YXXMM8VF2ZCYKCYAFQ3Y"
title: "Off AWS a waiting run goes on on the live code, only its plan is pinned"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "docs/drivers/azure.md"
  - "docs/drivers/digitalocean.md"
  - "docs/drivers/gcp.md"
  - "docs/drivers/server.md"
  - "runtime/cmd/guard/keyedwire/resume_version.go"
found_in:
  change: "01MB37BD0HW1KNX762YG2NNEKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "8999002a-ace6-41fe-855f-2c75d5ae4d18"
created_at: "2026-12-30T18:56:20.771Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What is wrong

On a server, Azure, Google Cloud and DigitalOcean a waiting run keeps the plan it started with, but its next step runs on the code of the release that is live when it goes on. A release that changes what a step does therefore changes runs that were already waiting. On AWS such a run is handed to the function version it started on.

A run on these targets also records no release, so nothing can say which releases waiting runs need.

## Fix

Record what each run started on there as well, then hand a waiting run to the revision or container of its own release, as `runtime/cmd/guard/keyedwire/resume_version.go` does on Lambda. Azure and Google Cloud keep earlier revisions and can start a job on an earlier image. A server keeps earlier containers. DigitalOcean runs one version at a time, so it needs another answer. Until then the four driver pages say that only the plan is pinned.
