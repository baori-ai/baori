---
id: "TD-01M98BTV6QXW2PQFF9CHB6J62S"
title: "Keyless CircleCI/Buildkite pin names a branch the certificate cannot prove"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "runtime/internal/dsse/keyless/keyless.go"
  - "runtime/internal/egret/gate/keys.go"
found_in:
  change: "01M985KK65DZ04KQKHY6E2M1X5"
  issue: "119"
  stage: "documentation_sync"
found_by: "paqad-review"
session: "ced491c8-dfac-443e-af77-bd4ea1f55dbe"
created_at: "2026-12-07T13:42:01.099Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

Fulcio's circleci-job and buildkite-job certificates carry no branch or checkout ref (no 1.14 for the V3 checkout-ref, no build_branch). The trust policy and stable id pin the branch (ciidentity.go stableIDs, pinOf), but runtime/internal/dsse/keyless/keyless.go subjectPinsIDs and gate/keys.go ciProviderPin accept any build of the pinned CircleCI pipeline definition or Buildkite pipeline, whatever branch. A build of an untrusted branch in the same pipeline can sign a test-environment release under an identity labelled @main. Scope is test environments only (keyless CI identities are test-scoped; production needs a person). Follow-up: say so in docs/drivers and the policy wizard (the branch is a label, not a bound), or verify the branch through a signed claim when Fulcio adds one.
