---
id: "TD-01M72PCRCWXSQ1PYTMCN4CBTCE"
title: "Spend record: no cross-process lock, and a failed partial write makes the record unreadable on next load"
kind: "debt"
severity: "medium"
status: "open"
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
closed_reason: null
---

## What

The month spend record (runtime/internal/store/spend/spend.go) serialises writers with an in-process mutex only. Two guard processes pointed at the same .baori/spend.jsonl never see each other's reservations (the index is built once at Open), so both can pass on the same month total; and a failed partial Write leaves a line without a newline that the next append joins, so the next load finds a broken middle line and fails closed for every run until a person edits the file. Fix later: an advisory file lock (or one guard per record, enforced), and on a failed write truncate back to the last good offset.
