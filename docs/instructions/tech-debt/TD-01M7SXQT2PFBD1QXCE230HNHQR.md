---
id: "TD-01M7SXQT2PFBD1QXCE230HNHQR"
title: "Acceptance 4 at 10,000 items misses NFR-4: each item's worker call carries the whole context"
kind: "debt"
severity: "medium"
status: "open"
files:
  - "runtime/cmd/guard/scale.go"
  - "runtime/internal/engine/kinds.go"
  - "runtime/internal/engine/step.go"
found_in:
  change: "01M7SDBKYCKCMDCRE2N459BAF0"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "a3408c4e-29f6-489c-a98a-26cbfeb1a09e"
created_at: "2026-11-19T12:50:37.729Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

NFR-4 asks acceptance 4 (a for each with tiny pages in shuffled lanes matching the in-order run) to finish within 300 seconds at 10,000 items on one server. Measured on 19 November 2026 on the development Mac, run alone with `BAORI_SCALE_ITEMS=10000`: it did not finish. The process was killed by the system after 2,927 seconds. Smaller runs show the time grows with the square of the items: 500 items take 4.0 seconds and 1,000 items take 13.1 seconds for the three runs of the scale mode.

## Why

Every call the engine makes to the worker for one item (`/map` and `/execute`) carries the whole run context, and the context holds the loop's list. At 1,000 items the stub worker got 12,010 requests holding 480 MB, about 40 KB each. At 10,000 items that is about 120,000 requests of about 400 KB each, near 48 GB. Store writes and the shuffled lanes are a small share of the time (under 5 percent of the profile).

## Why it stays open

The clean fix sends each call only what its step reads, or leaves the loop's list out of an item's context. Both change the worker contract: developer step code may read any earlier value of the context today. That needs a ruling and a change in the TypeScript worker as well as the engine. The 300 second target stays as it is. The CI run of acceptance 4 at 200 items passes.
