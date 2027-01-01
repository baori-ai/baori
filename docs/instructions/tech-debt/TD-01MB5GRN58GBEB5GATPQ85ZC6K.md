---
id: "TD-01MB5GRN58GBEB5GATPQ85ZC6K"
title: "An older AWS environment keeps its server keys in the folder all older ones share"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "runtime/cmd/guard/cryptowire/cryptowire.go"
  - "runtime/internal/drivers/aws/driver/location.go"
found_in:
  change: "01MB37BD0HW1KNX762YG2NNEKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "8999002a-ace6-41fe-855f-2c75d5ae4d18"
created_at: "2026-12-31T07:41:52.617Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

On AWS a new environment keeps its server keys in a folder of its own, `baori/keys/<environment id>/`. An environment made before that keeps them right under `baori/keys/`, which every older environment of the account and region shares, and a deploy never moves them. So a second older environment cannot start, and an older function on the shared runtime role can reach the keys of every environment, as it already reaches every secret under `baori/`.

An older environment that is removed and attached again gets a new function and with it a folder of its own. Its data is still there, but keys that were changed since its first start stay in the old folder. Its guard then refuses to start, names each missing key and says to copy it, so nothing is served from data it cannot open. A person copies those secrets by hand, as `docs/drivers/aws.md` says: Baori has no step for it.

## Why it is not fixed now

Moving keys means copying secrets with a right no role of Baori holds today, and a guard that cannot find a key can read nothing it stored. It needs a step a person starts, with a check that each key was copied before the folder changes.

## Fix

A signed step that copies the keys of one environment to its own folder, reads each back, sets `BAORI_KEYS_PATH` and moves the function to the environment's own role. When no function is left on the shared runtime role, take `baori/keys/*` out of that role's policy.
