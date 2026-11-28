---
id: "TD-01M8HYA6A990A9D7KFYTKCA1CP"
title: "Azure and Google Cloud sign in with a secret; keyless federation is not built"
kind: "follow-up"
severity: "medium"
status: "open"
files:
  - "runtime/internal/drivers/azure/auth.go"
  - "runtime/internal/drivers/gcp/auth.go"
found_in:
  change: "01M8HT3D7RWRDKE506V8H6E9JV"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ea526ba5-460c-4bac-9a5e-16bb6df49599"
created_at: "2026-11-28T20:42:26.441Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

Change 01M8HT3D7RWRDKE506V8H6E9JV (ruling OQ-P, 28 November 2026) signs in to Azure with a client secret and to Google Cloud with a service account key JSON. Both are secrets the customer must create and rotate. Keyless sign-in (Azure federated credentials, Google Workload Identity Federation) is not built, because it needs an identity provider most first deployers do not have.

Today's behaviour is pinned by `TestAC45TheClientSecretTravelsOnlyInTheTokenRequestAndTheBearerTokenOnlyInTheHeader` in `runtime/internal/drivers/azure/auth_test.go` and by `TestAC48CredentialsSourcesAreEnvOrEnvWithAPrefixAndNothingElse` in `runtime/internal/drivers/gcp/auth_test.go`. Both secrets stay in memory, are redacted, and never reach a state or release file.

## Fix

Add a federated credential exchange to both drivers (a token from the customer's identity provider swapped for a cloud token) and keep the secret path as the fallback. Update the two tests above when it lands.
