---
id: "TD-01M7QEH1BG6AWG8PDCENTHSM49"
title: "Run and sync leases use each guard's own clock, so cross-host clock skew over the lease term breaks exclusivity"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/engine/runlock/lease.go"
  - "runtime/internal/store/sqlstore/claimtable/leases.go"
found_in:
  change: "01M7Q85NN9S2J65NVHKXS7M45C"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "b807971f-a89e-4601-a61d-351cbb6aea80"
created_at: "2026-11-18T13:46:18.322Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

Run and sync leases are stamped and compared with each guard process's own clock (runlock/lease.go:71-86, syncs/lease.go:42-43, claimtable/leases.go:16-18 compare until_at against the caller's now). Two guards on different hosts sharing one Postgres store with clocks skewed by more than the 30 second term can each judge the other's lease lapsed, so INV-8 then rests on NTP. Fix later: take now from the database (now() on Postgres) inside the take statement, or bound and document the allowed skew in the Configuration page.
