---
id: "TD-01M8M1X5ZA5GCV9B4FB7N3348Y"
title: "The compose proof of calls between agents hangs on main: the caller key is read as not P-256"
kind: "bug"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/peers/e5_compose_dockerproofs_test.go"
  - "runtime/internal/peers/list.go"
found_in:
  change: null
  issue: null
  stage: null
found_by: "orchestrator"
session: "cacb5d7a-1b9b-4f61-86f9-7b858464ed61"
created_at: "2026-11-29T16:23:43.273Z"
reopened_at: null
issue: null
closed_reason: "TestComposeCallsBetweenAgentsWithEgretStopped passes since e06d02c5: desk is reached through an HTTPS front on the compose network, not the Docker host gateway."
---

## What

`TestComposeCallsBetweenAgentsWithEgretStopped` (`runtime/internal/peers/e5_compose_dockerproofs_test.go`) fails on `main` at `3305a398`, with the runtime image rebuilt from `main` and run alone through `scripts/dockerproofs.mjs`. The listed call from shop to desk does not finish within `Prefer: wait=25`, so shop answers `202` with the run to follow instead of the finished step:

```
e5_compose_dockerproofs_test.go:300: shop answered /ask-refund with 202 {"follow":{...},"runId":"run_..."}
```

The guards log `a call of the trust policy names a caller key that is not a P-256 key; it admits nothing caller=desk-production callee=shop-production` and `the who-may-call-whom list is closed, so every call is refused until the policy feed verifies again`.

Found while checking change 01M8KW7PDSJQEJRMSQZ3QBXH77 (Meeting Follow-up F4 to F10), which does not touch the peers or the trust policy. The other Docker proofs that failed in the same full run passed when run alone.

Fix: find why the compose feed's caller key is read as not P-256 (the fixture keys of `composeFeed` or the policy reader), restore the proof, and add a unit test in `runtime/internal/peers` that fails on the cause.

## Closed on 30 December 2026

The recorded cause was wrong. Docker Engine maps the host gateway to 0.250.250.254, and the runtime fence refuses 0.0.0.0/8, so shop's call to desk parked (D-01M8XQJVXR7XD34XWV876BZNTZ). Commit `e06d02c5` put desk's HTTPS front on the compose network. `TestComposeCallsBetweenAgentsWithEgretStopped` passes alone on this machine and in CI (30 December 2026, run 52699526619, job 163161609338), and its output holds no P-256 warning. The reading of a caller key that is not a P-256 key has its unit test, `TestUE33ACallWhoseCallerKeyIsNotAKeyAdmitsNothing` in `runtime/internal/peers/list_test.go`.
