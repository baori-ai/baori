---
id: "TD-01MABTKX1CAWYNVVV0J6JG6VE0"
title: "Older checks and release jobs may run longer than 8 minutes"
kind: "debt"
severity: "low"
status: "open"
files:
  - ".github/workflows/checks.yml"
  - ".github/workflows/npm-release.yml"
found_in:
  change: "01MABJ7D9PDBRCZ313HMTZZXD8"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "d486dc60-e860-4670-bd9e-b315c13e8353"
created_at: "2026-12-21T08:13:47.309Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What is wrong

Every job that change 01MABJ7D9PDBRCZ313HMTZZXD8 adds stops after 8 minutes. The older jobs of `.github/workflows/checks.yml` and `npm-release.yml` may run longer: framework, view and go-race have limits of 30 minutes, the tooling shards of 25, and dockerproofs of 60.

## Fix

Measure each job on a few green runs of main, split the slow ones into shards and set each limit to 8 minutes where that is possible.

## Measured on 30 December 2026

In CI run 52699526619 these jobs were over 8 minutes: view 16, dockerproofs rest 2/2 15.7, framework 13.3, tooling 3/8 10.2, tooling 2/8 9.5, dockerproofs rest 1/2 9.2 and tooling 5/8 8.5. The view job ran its suite twice, since Node could not read one coverage file. Now tooling has 10 shards, the rest round of the Docker proofs 6, framework 3 and view 2, all dealt by those measured seconds, and `cmd/guard` is dealt in two parts. The new times are an estimate until a CI run shows them. The limits in the workflow stay as they are until then.
