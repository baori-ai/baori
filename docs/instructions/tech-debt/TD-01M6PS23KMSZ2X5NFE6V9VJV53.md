---
id: "TD-01M6PS23KMSZ2X5NFE6V9VJV53"
title: "Routes around an approval's false that stay open, to settle before live money"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/engine/skip_hold.go"
  - "runtime/internal/engine/skip_open_routes_test.go"
found_in:
  change: "01M6PK1RMJMKXPXG5DJE1J9EYT"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "4190822f-71a1-48f8-a070-73b2810f16b5"
created_at: "2026-11-05T21:15:27.192Z"
reopened_at: null
issue: null
closed_reason: "Closed by the owner's ruling D-01M6ZF33EQJEYSTNWR43H4FD3N. In live mode a false never skips asking, so the lying tool result and the wrong value in the data reach a person (TestAC1ALyingToolResultAsksAPersonInLiveMode, TestAC2AWrongValueAlreadyInTheDataAsksAPersonInLiveMode); on fakes they still clear a skip by design (TestOnFakesALyingToolResultStillClearsASkip). In both modes a skip clears only the write it binds: a second write under the line, held as text, or after a lower or strict check is refused (TestAC3ASecondWriteAfterASkipIsRefusedWhateverItHolds), a later write after a group false skipped its approval is refused (TestAC4ALaterWriteAfterAGroupFalseSkippedItsApprovalIsRefused), and a fallback's own field under the line or held as text is refused when every approval binding its origin was skipped (TestAC5AFallbacksOwnFieldAfterASkipIsRefusedWhateverItHolds). The plain step misdeclared as a read stays open and moved to TD-01M6ZFH7QSHCN0Y1YAJRGKY1FB."
---

## What

These routes still let a write out with nobody asked after an approval's false. The value-seen rule (`runtime/internal/engine/skip_hold.go`) closed the rest of TD-01M6NTKQPM705NT2X6K7FVV01V and does not reach these. Each has a test pinning that it stays open, so a closed route shows up as a failing test.

- A lying tool result: a tool that reports 40 for a 4000 order gets an own false, and the amount it reports is in the context. Pinned by `TestOpenRouteALyingToolResultStillClearsASkip`.
- A wrong value already in the data: a value the context holds clears the skip, whichever field it came from. Pinned by `TestOpenRouteAWrongValueAlreadyInTheDataStillClearsASkip`.
- A second write under the line: pinned by `TestOpenRouteASecondWriteUnderTheLineGoesOut`.
- A second write held as text: pinned by `TestOpenRouteASecondWriteHeldAsTextGoesOut`.
- A second write after a skip whose check is `<` or `===`: such a check has no line, so any amount goes out, 99999 in the test. The owner carried it here (D-01M6PVBZ3XWC30JN2YYAXFGQ1J). Pinned by `TestOpenRouteASecondWriteAfterASkipWithALowerOrStrictCheckGoesOut`.
- A later write after a group whose false condition skipped the approval inside it: that approval never ran, so it holds nothing, whatever its check. The owner carried it here (D-01M6PVBZ3XWC30JN2YYAXFGQ1J). Pinned by `TestOpenRouteALaterWriteAfterAGroupFalseSkippedItsApprovalGoesOut`.
- A plain step misdeclared `access: read`: a guard check cannot tell it from a real read. Pinned by `TestOpenRouteAPlainStepMisdeclaredAsAReadRuns`.
- A fallback's own field under the line: D-01M6NWBRXCV9K2H0AZXRXXMNTZ left it going out. Pinned by `TestAFallbacksOwnNumberUnderTheLineOfASkipGoesOut`.
- A fallback's own field held as text: pinned by `TestOpenRouteAFallbacksOwnFieldHeldAsTextGoesOut`.

## Why it is not fixed here

The owner chose the value-seen rule and to name what is left (answer Q1 of change 01M6PK1RMJMKXPXG5DJE1J9EYT). A guard reading data cannot tell a true value from a false one, and a declared link between a condition and a write is a plan change that change ruled out.

## Follow-up

Settle these before live money. A declared link between the condition and the write it clears would close most of them.
