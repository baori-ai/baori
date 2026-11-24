---
id: "TD-01M87575NDM1X6HTZKMG1Z54BZ"
title: "Run the sandbox tooling once against real AWS (AC-24): setup, tests, sweep, teardown"
kind: "follow-up"
severity: "medium"
status: "open"
files:
  - "docs/drivers/aws-sandbox-run-2026-11.md"
  - "scripts/aws-sandbox.mjs"
found_in:
  change: "01M86T7BGD1PGDYK8K05FR9XGP"
  issue: null
  stage: "documentation_sync"
found_by: "paqad-documentation-sync"
session: "34a22eae-47df-41a7-bf49-79bf61f21363"
created_at: "2026-11-24T16:11:28.760Z"
reopened_at: null
issue: null
closed_reason: null
---

## What


`scripts/aws-sandbox.mjs` (setup, sweep, teardown, env) and the manual workflow `.github/workflows/aws-sandbox-nightly.yml`
are tested only against a fake CLI runner. Nobody has yet run setup with administrator credentials, the five
`TestSandbox*` tests as `sandbox-deployer`, the sweep as `sandbox-sweeper` and teardown once against a real sandbox
account (AC-24). Do that run, wait 6 to 9 minutes after setup, and record the result in
`docs/drivers/aws-sandbox-run-2026-11.md`.

## Progress, 24 November 2026

Setup ran with administrator credentials (three workarounds, in TD-01M87576FMQ5Y9MSPS83WAYSVV), and the sandbox tests
ran as `sandbox-deployer`: A1, A2, A3, A5 and A7 passed and A4 found TD-01M86VNJ400XH15GRSK9YDB4FV. The sweep as
`sandbox-sweeper` and teardown have not run yet; the sandbox is kept for the nightly workflow.
