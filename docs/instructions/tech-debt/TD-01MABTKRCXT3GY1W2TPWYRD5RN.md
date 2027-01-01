---
id: "TD-01MABTKRCXT3GY1W2TPWYRD5RN"
title: "The Baori and Egret plugins carry no guard, so baori dev from a plugin cannot start"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "packages/baori/src/cli/program/find.ts"
found_in:
  change: "01MABJ7D9PDBRCZ313HMTZZXD8"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "d486dc60-e860-4670-bd9e-b315c13e8353"
created_at: "2026-12-21T08:13:42.566Z"
reopened_at: null
issue: null
closed_reason: "Ruled in change 01MB37BD0HW1KNX762YG2NNEKX: a plugin ships no guard and no deploy program. The baori in it says in one line to run npm install baori in the project, and scripts/plugin-validate.mjs refuses a built plugin with any program inside."
---

## What

## What is wrong

The Baori plugin and the Egret plugin (`plugins/baori`, `plugins/build`) carry no guard and no deploy program. A project that runs `baori` from a plugin has no `@baori/runtime-<os>-<cpu>` package beside it, so `baori dev` stops with `guard-not-installed` and its plugin sentence. Before change 01MABJ7D9PDBRCZ313HMTZZXD8 the plugin could not start a guard either.

## Fix

Rule whether the plugin ships the programs (about 37 MB for each platform) or tells the person to install `baori` in the project. The locator is `packages/baori/src/cli/program/`.
