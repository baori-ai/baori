---
id: "TD-01MB4WM9XP5SXQ4QQTD5MZA2QZ"
title: "No deploy sets live mode, so a deployed runtime image serves on fakes"
kind: "gap"
severity: "high"
status: "open"
files:
  - "runtime/cmd/bootstrap/boot.go"
found_in:
  change: "01MB37BD0HW1KNX762YG2NNEKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "8999002a-ace6-41fe-855f-2c75d5ae4d18"
created_at: "2026-12-31T01:49:58.498Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

The runtime image serves on fakes unless `BAORI_GUARD_MODE=live` is set (`runtime/cmd/bootstrap/boot.go`). No cloud driver, no step of `baori deploy` and no Dockerfile that `baori build --image` writes sets it. The section Live mode of each guide in `docs/drivers/` tells the reader where to set it on AWS, Azure, Google Cloud and DigitalOcean. The server driver starts its container with the settings of the attach alone, so there it cannot be set at all.

Seen on 31 December 2026 with the real image on the AWS emulator: the deployed guard logged `mode=fakes`. On fakes each copy of the function also seals run inputs under a key of its own, so a run that waits cannot be read by the next copy or the next release. In live mode both copies read the one key from Secrets Manager, and `TestAC95ARemovalWaitsForARunThatTheVersionItStartedOnEnds` proves it.

What to rule on: who says that an environment is live (the environment's name, a flag of `baori deploy`, or the go-live step), and what a deploy says when it is not. Fakes as the default is the safe side and stays until then.
