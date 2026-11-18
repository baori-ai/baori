---
id: "TD-01M7PQ5XQHW23FQ0NC1N639RA7"
title: "A settle in the month after its reservation leaves the spend file's reservation open"
kind: "bug"
severity: "low"
status: "open"
files:
  - "runtime/internal/store/spend/spend.go"
found_in:
  change: "01M7PMKFN7EK1FV3MN9KMD0H9K"
  issue: null
  stage: "checks"
found_by: "orchestrator"
session: "54fd3b33-3a71-4d54-8c2f-a2d80a89245e"
created_at: "2026-11-18T06:58:16.916Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

runtime/internal/store/spend/spend.go count() files a settle under the month of the settle entry, which the ledger stamps with the time of the settle. A call reserved on the last second of a month and settled in the next leaves its reservation open in the reserved month, where it counts at its worst case until the month is pruned, and adds the real cost to the next month too.

## Effect

Only a guard on --store memory keeps the spend file; a durable store keeps the month spend in its tables, which close the reservation in the month it was reserved in. On the file, a call across a month change over-counts: the old month fails closed early by up to the call's worst case. It never under-counts.

## Pinned by

TestTD01M7PQ5XQHWSpendFileSettleAcrossAMonthChangeLeavesTheReservationOpen in runtime/internal/store/storetest/storetest_test.go.

## Fix

Have count() look the call up in the month its reservation sits in, as spendtable does, or retire the file once a memory-store guard can keep the spend in the in-memory store.
