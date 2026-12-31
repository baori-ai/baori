---
id: "TD-01MB5GRPDQDJ2YMCF4S17XMNDY"
title: "The AWS sandbox sweep leaves the server keys of a finished test environment"
kind: "gap"
severity: "low"
status: "open"
files:
  - "scripts/aws-sandbox/sweep.mjs"
found_in:
  change: "01MB37BD0HW1KNX762YG2NNEKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "8999002a-ace6-41fe-855f-2c75d5ae4d18"
created_at: "2026-12-31T07:41:53.916Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

The nightly sandbox sweep on AWS finds what a finished test environment left by the tag `baori:sandbox`. The secrets a guard makes for its own keys carry only the id of the key, so the sweep does not see `baori/keys/<environment id>/` and leaves it. Each secret costs about 0.40 USD a month.

## Why it is not fixed now

The sweeper may delete a secret only when it carries the sandbox tag. Deleting an untagged one needs a wider right, or a tag the guard puts on its key secrets.

## Fix

Give the guard the tags of its environment to put on a key secret when it makes one, so the sweep finds and may delete them by the same rule.
