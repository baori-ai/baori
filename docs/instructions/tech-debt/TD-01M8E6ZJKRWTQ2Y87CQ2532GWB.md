---
id: "TD-01M8E6ZJKRWTQ2Y87CQ2532GWB"
title: "The owner has not yet filled the runtime pin and the Baori release key files"
kind: "gap"
severity: "medium"
status: "closed"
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
closed_reason: "The pin and the release key are filled and node scripts/deploy-pin.mjs check verifies them; filled in 3f3a6e15, cceaefb5 and 87f43550, merged as bf88f352."
---

## What

runtime/cmd/deploy/runtime-pin.json and runtime/cmd/deploy/release-key.pub ship empty. deploy fails closed (key-unset / deploy-pin-mismatch), so nothing unsafe installs, but `baori deploy` cannot install anything until Baori's release pipeline writes a signed pin and the release public key. Needed: a release job that writes both, and a release-build check that refuses an empty pin or key. The test-only overrides BAORI_DEPLOY_PIN_FILE and BAORI_DEPLOY_PIN_KEY_FILE are read by the production binary too; gate them behind a build tag or log a loud line when in effect.

## Narrowed to the owner step (change 01M8GHKMM2QRQEVQD6NTV1MG49)

Commit 6e910747 ships the verifying fill tool and the release-build check that refuses an empty pin or key, and gates the test-only overrides. What is left is a step only the owner can do: fill `runtime/cmd/deploy/runtime-pin.json` and `runtime/cmd/deploy/release-key.pub` with a signed pin and Baori's release public key from the release pipeline, using the fill tool described in `runtime/cmd/deploy/README.md`. Until then `baori deploy` fails closed and installs nothing. No code change is open on this entry.

## Closed on 30 December 2026

The release pipeline filled `runtime-pin.json` and `release-key.pub` in `runtime/cmd/deploy` and in `packages/baori` on 15 December 2026 (`3f3a6e15`, `cceaefb5`, `87f43550`, merged as `bf88f352`). `node scripts/deploy-pin.mjs check` verifies them and fails when either is empty.
