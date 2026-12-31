---
id: "TD-01MB4TNFJGFVV9BS8T2K483M65"
title: "No git hook stops a real case from being committed with git add -f"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "docs/requirements.md"
  - "packages/baori/src/cli/build/gitignore.ts"
found_in:
  change: "01MB37BD0HW1KNX762YG2NNEKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "8999002a-ace6-41fe-855f-2c75d5ae4d18"
created_at: "2026-12-31T01:15:39.923Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What is wrong

`.gitignore` keeps a captured real case out of git, and no git hook stops `git add -f` and a commit. `baori build`, `baori deploy` and `baori release` refuse a project while git tracks such a case, and they name the file. By then it may stand in a commit that was pushed.

## Why after launch

A hook changes how git works on a person's computer, and many projects run a hook manager of their own already. That needs a choice the person makes, not a file Baori writes unasked. The refusal at build finds the case before any release.

## What would close it

An offer in `baori create` and a command to add the check to the hooks of a project, beside a hook manager that is there, with a test that a commit with a real case is stopped and named.
