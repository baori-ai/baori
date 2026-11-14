---
id: "TD-01M72PCRCWXSQ1PYTMCN4CBTCE"
title: "Spend record: no cross-process lock, and a failed partial write makes the record unreadable on next load"
kind: "debt"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/store/spend/spend.go"
found_in:
  change: "01M72AH8DYQ78FHDGAHXGMEDC9"
  issue: "21"
  stage: "review"
found_by: "paqad-review"
session: "6225ad57-c2d2-41d1-afaf-57c10a9c1ffc"
created_at: "2026-11-10T12:19:43.610Z"
reopened_at: null
issue: null
closed_reason: "Reserve and Append take a lock across processes on spend.jsonl.lock and count the lines other guards appended before they decide; a write that fails part way is cut back to the last good line; the file format is unchanged (hardening sweep 2, FR-17). Tests: TestTD01M72PCRCW* in runtime/internal/store/spend/write_test.go."
---

## What

The month spend record (runtime/internal/store/spend/spend.go) serialises writers with an in-process mutex only. Two guard processes pointed at the same .baori/spend.jsonl never see each other's reservations (the index is built once at Open), so both can pass on the same month total; and a failed partial Write leaves a line without a newline that the next append joins, so the next load finds a broken middle line and fails closed for every run until a person edits the file. Fix later: an advisory file lock (or one guard per record, enforced), and on a failed write truncate back to the last good offset.

## Closed by hardening sweep 2 (14 November 2026)

`Book.Reserve` and `Book.Append` take an flock on `spend.jsonl.lock` (`runtime/internal/store/spend/shared.go`), count every line other guards appended since the held offset, cut a torn last line, and cut a write that fails part way back to the last good line. Proofs: `TestTD01M72PCRCWAc28...` and `TestTD01M72PCRCWAc31...` in `runtime/internal/store/spend/write_test.go`.
