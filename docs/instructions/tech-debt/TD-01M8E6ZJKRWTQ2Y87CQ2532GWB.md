---
id: "TD-01M8E6ZJKRWTQ2Y87CQ2532GWB"
title: "Runtime pin and Baori release key ship as empty placeholders; test-only pin overrides read in production"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "runtime/cmd/deploy/pin.go"
  - "runtime/cmd/deploy/release-key.pub"
  - "runtime/cmd/deploy/runtime-pin.json"
found_in:
  change: "01M8DZFD8RPKMQGFRDA1JAXWTV"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "d6cd7b21-78d2-4755-b62d-c4cfa48d91a6"
created_at: "2026-11-27T09:56:58.068Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

runtime/cmd/deploy/runtime-pin.json and runtime/cmd/deploy/release-key.pub ship empty. deploy fails closed (key-unset / deploy-pin-mismatch), so nothing unsafe installs, but `baori deploy` cannot install anything until Baori's release pipeline writes a signed pin and the release public key. Needed: a release job that writes both, and a release-build check that refuses an empty pin or key. The test-only overrides BAORI_DEPLOY_PIN_FILE and BAORI_DEPLOY_PIN_KEY_FILE are read by the production binary too; gate them behind a build tag or log a loud line when in effect.
