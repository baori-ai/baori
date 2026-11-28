---
id: "TD-01M89KN0WFZ4SHPYFSXXE0K889"
title: "The Data API store fails a statement on one transport error and hides its cause"
kind: "bug"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/store/dataapi/transport.go"
found_in:
  change: null
  issue: null
  stage: null
found_by: "orchestrator"
session: "56293b89-2446-4c00-8fb2-d8013d46aa72"
created_at: "2026-11-25T15:02:11.550Z"
reopened_at: null
issue: null
closed_reason: "Fixed: transport.post keeps the cause beside ErrUnreachable; unsent calls, reads and BeginTransaction retry under a 3 try, 5 s cap; a sent write is never resent (change 01M8GHKMM2QRQEVQD6NTV1MG49, AC-22..AC-25)."
---

## What

## What

On 25 November 2026 one case of `TestSandboxStoreConformance` (41, paging) failed with "the Data API store
baori_sandbox_* did not answer; check the cluster and the endpoint in the environment" in the middle of a run, and
passed twice when run again. `transport.post` in `runtime/internal/store/dataapi/transport.go` turns any error from
the HTTP client into `ErrUnreachable` with that sentence, drops the underlying error, and retries nothing. One
dropped connection fails the statement, and the operator cannot tell a timeout from a refused TLS handshake or a DNS
failure.

## Fix

Retry a statement that is safe to repeat (or that never reached AWS) on a transport error a few times with backoff,
and keep the underlying error's kind (timeout, connection reset, TLS, DNS) in the logged error while the sentence
still names only the connection. Test both on a fake transport.
