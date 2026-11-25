---
id: "TD-01M87HTMACH6NQG3H7T7JRXY6X"
title: "baori deploy --target aws cannot deploy from the CLI: credentials rewritten, no account or region"
kind: "bug"
severity: "high"
status: "closed"
files:
  - "packages/baori/src/cli/deploy/deploy-command.ts"
found_in:
  change: null
  issue: null
  stage: null
found_by: "orchestrator"
session: "56293b89-2446-4c00-8fb2-d8013d46aa72"
created_at: "2026-11-24T19:51:49.275Z"
reopened_at: null
issue: null
closed_reason: "baori deploy passes --credentials through as env or env:PREFIX, has --account and --region, and refuses --state with --target aws; a test runs the built argument list through runtime/cmd/deploy's flag parser (fix 4 of fix/real-aws-sandbox-faults)"
---

## What

## What

`baori deploy --target aws` cannot deploy from the CLI. Run on real AWS on 24 November 2026 as `sandbox-deployer`:

- `packages/baori/src/cli/deploy/deploy-command.ts` passes `--credentials X` to the Go command as
  `--credentials "the environment variable X"`. The AWS driver accepts only `env` or `env:<PREFIX>`, so
  `baori deploy --target aws --credentials env` stops at "reach the target" with `deploy-access-missing`.
- The CLI has no `--account` or `--region` flag (`deploy-flags.ts`), while `runtime/cmd/deploy` uses both for
  `--target aws`.
- `--state` is used only by the server target; for `--target aws` it is accepted and silently ignored.

Calling `go run ./cmd/deploy --target aws --account ... --region ... --credentials env` directly works: the deploy,
a second identical deploy (5.4 s, nothing repeated) and `--estimate` all succeeded, and `--rollback` refused correctly
with one release.

## Fix

Pass `--credentials` through unchanged for the AWS target (or translate per target), add `--account` and `--region`
to the CLI, and refuse or document `--state` for AWS. Add a test that runs the CLI's argument list for `--target aws`
against the Go command's flag parser.
