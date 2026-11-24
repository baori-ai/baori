---
id: "TD-01M87HTMR7E7NW8XV6ZTKWDP0T"
title: "Two image signature formats, and deploy reports any verification failure as a wrong key"
kind: "bug"
severity: "medium"
status: "closed"
files:
  - "packages/baori/src/cli/deploy/deploy-command.ts"
found_in:
  change: null
  issue: null
  stage: null
found_by: "orchestrator"
session: "56293b89-2446-4c00-8fb2-d8013d46aa72"
created_at: "2026-11-24T19:51:49.718Z"
reopened_at: null
issue: null
closed_reason: "the cosign bundle is the one format for build, ship, deploy, imagesig and the sandbox setup; imagesig still reads a plain base64 signature made earlier; checkImage names the failed check and keeps deploy-wrong-key for a real key mismatch (fix 5 of fix/real-aws-sandbox-faults)"
---

## What

## What

The image signature has two formats in the repo. `baori deploy` (`checkImage` in
`packages/baori/src/cli/deploy/deploy-command.ts`) verifies `--signature` as a cosign bundle. The sandbox tooling
(`scripts/aws-sandbox/setup-image.mjs`) writes a plain base64 signature with `--output-signature`, which
`runtime/internal/imagesig` and the sandbox tests accept. So the tooling's output cannot be deployed with the CLI.

`checkImage` also turns every error from `verifyBuilt` into `deploy-wrong-key` ("is not signed with the key given by
--key"), whatever failed: a bundle it could not read, a missing cosign, or a real key mismatch. On 24 November 2026 it
reported a wrong key for an image that was signed with that very key, in the plain format.

## Fix

Pick one signature format for build, ship, deploy and the sandbox tooling (the bundle, since cosign 3 defaults to it)
and have `imagesig` read it; until then, have the tooling write both. Let `checkImage` say which check failed, and keep
`deploy-wrong-key` for a real key mismatch.
