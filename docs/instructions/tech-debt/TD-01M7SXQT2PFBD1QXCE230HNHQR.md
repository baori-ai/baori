---
id: "TD-01M7SXQT2PFBD1QXCE230HNHQR"
title: "Acceptance 4 at 10,000 items misses NFR-4: each item's worker call carries the whole context"
kind: "debt"
severity: "medium"
status: "closed"
files:
  - "runtime/cmd/guard/scale.go"
  - "runtime/internal/engine/kinds.go"
  - "runtime/internal/engine/step.go"
  - "runtime/internal/engine/heldctx/heldctx.go"
  - "runtime/internal/engine/scope/base.go"
  - "packages/baori/src/worker/held/held-contexts.ts"
found_in:
  change: "01M7SDBKYCKCMDCRE2N459BAF0"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "a3408c4e-29f6-489c-a98a-26cbfeb1a09e"
created_at: "2026-11-19T12:50:37.729Z"
reopened_at: null
issue: null
closed_reason: "Change 01M8GHKMM2QRQEVQD6NTV1MG49 (ruling Q9) sends a loop's shared context to the worker once per drive, keyed by its digest, and each item call carries only what the item set: acceptance 4 at 10,000 items took 44.6 s for the three runs (peak memory 886 MB), and worker bytes at 400 items are 2.0 times those at 200 (TestAC38WorkerBytesGrowLinearly)."
---

## What

NFR-4 asks acceptance 4 (a for each with tiny pages in shuffled lanes matching the in-order run) to finish within 300 seconds at 10,000 items on one server. Measured on 19 November 2026 on the development Mac, run alone with `BAORI_SCALE_ITEMS=10000`: it did not finish. The process was killed by the system after 2,927 seconds. Smaller runs show the time grows with the square of the items: 500 items take 4.0 seconds and 1,000 items take 13.1 seconds for the three runs of the scale mode.

## Why

Every call the engine makes to the worker for one item (`/map` and `/execute`) carries the whole run context, and the context holds the loop's list. At 1,000 items the stub worker got 12,010 requests holding 480 MB, about 40 KB each. At 10,000 items that is about 120,000 requests of about 400 KB each, near 48 GB. Store writes and the shuffled lanes are a small share of the time (under 5 percent of the profile).

## Why it stayed open

The clean fix sends each call only what its step reads, or leaves the loop's list out of an item's context. Both change the worker contract: developer step code may read any earlier value of the context today. That needs a ruling and a change in the TypeScript worker as well as the engine. The 300 second target stays as it is. The CI run of acceptance 4 at 200 items passes.

## How it closed

Ruling Q9 of change 01M8GHKMM2QRQEVQD6NTV1MG49: step code may still read any earlier value of the context, and the context is sent once per drive keyed by its digest (FR-18).

- The engine (`runtime/internal/engine/heldctx/heldctx.go`) gives each `/map` and `/execute` call of a loop item only the values the item set, plus the run id and the SHA-256 digest of the context the loop's items share. It hands that shared context to the worker once per drive on `POST /context` and tells the worker on `POST /context/drop` when the drive ends. A shared context under 4 KiB, or a worker that cannot hold one, still gets the full context on every call.
- The worker (`packages/baori/src/worker/held/held-contexts.ts`) keeps a context only when the SHA-256 of the text it got is the digest named, per run and digest, at most 16 per run and 128 MiB in all with the oldest dropped first, and drops a run's contexts when its drive ends (INV-11). It lays each call's values over the held context, so the step code sees the full context. A call naming a context the worker does not hold gets `409 {"contextUnknown": true}`; the engine sends the context again and retries, then sends the full context on the call (AC-39). A call only ever reads a context of the run it names (INV-12).

Measured on 28 November 2026 on the development Mac, run alone with `BAORI_SCALE_ITEMS=10000` (AC-37): acceptance 4 passed, the shuffled lanes matched the in-order result in 11.8 s, the three runs of the scale mode took 44.6 s, the test process took 45.0 s wall time, and peak memory (maximum resident set) was 886 MB. Before the change this run was killed after 2,927 s. At 1,000 items the three runs now take 1.6 s (13.1 s before). In CI, worker bytes at 400 items are 2.0 times those at 200 (AC-38, limit 2.2).
