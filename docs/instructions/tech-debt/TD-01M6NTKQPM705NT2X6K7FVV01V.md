---
id: "TD-01M6NTKQPM705NT2X6K7FVV01V"
title: "An approval's false still lets some writes out with nobody asked: the routes the line rule does not hold"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/engine/own_check.go"
found_in:
  change: "01M6NMPKCAZH3ZXR5FAAFA6Z0N"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "74e24991-53bc-43c7-9fba-c152607fac47"
created_at: "2026-11-05T12:23:18.976Z"
reopened_at: null
issue: null
closed_reason: "Change 01M6PK1RMJMKXPXG5DJE1J9EYT adds the value-seen rule and holds the routes around a skip, with one test per route in runtime/internal/engine/skip_routes_test.go. Closed by route: lower ops, strict ops and a bare boolean, a number held as text, another order id or recipient, a number under the line, a condition with no binds, a second write over the line, and a read fallback over the line. What stays open is carried by name, each with a pinning test, into TD-01M6PS23KMSZ2X5NFE6V9VJV53: a lying tool result, a wrong value already in the data, a second write under the line or held as text, a plain step misdeclared access read, and a fallback's own field under the line or held as text."
---

## What

## What

An approval's false now stands only when the check in the plan agrees and, with an upper-line check, no number in the bound write crosses the line. These routes to a large write with nobody asked stay open.

- Conditions with no upper line: `===`, `<`, `<=`, `!==` and a bare boolean. The line rule of FR-56 holds only for `>` and `>=` with a number.
- An amount held as text: `"99999"` passes, since numbers held as text are not held. Holding them would ask at an order id such as `1042`.
- Another order id or recipient in the bound write.
- A number under the line: a 99 refund under a line of 100, whatever the real total.
- A lying tool result: `order.total` comes from a tool in the worker, so a tool that reports 40 for a 4000 order gets an own false.
- An approval with a condition and no `binds`: its skip binds nothing, so a later write sends 99999 with nobody asked.
- A second write the approval does not bind: it sends 99999 after the skip.
- A fallback declared `access: read`: with a `cents` of 9999900 after a skip it runs, status completed, one execute, since only writes are held. Proven by the review's overlay. D-01M6NWBRXCV9K2H0AZXRXXMNTZ decided to hold a fallback's own numbers, and the build reads that as a write fallback, so this misdeclared read is open and not settled by that decision.

An approver raising an amount is not on this list: `checkLimit` already stops it.

A fallback's own field is not on this list either. It went out at 9999900 after a skip until the owner's decision D-01M6NWBRXCV9K2H0AZXRXXMNTZ. A number of a fallback's own that crosses the line of the check that cleared the skip now stops the send with a stated failure (`TestAFallbacksOwnNumberOverTheLineOfASkipIsStoppedWithAStatedFailure`). The list above still applies to it: under the line or held as text, it goes out.

## Why it is not fixed here

The owner's shape is one read, one op and one value (D-01M6NM2GFYTPZKJ04JXNGT98G7), with the line rule added by answer P1 (D-01M6NP6WKGQAQJEJ477ZRQRG2H). `TestTheLineHoldsEveryNumberInTheBoundWrite` and `TestALowerOpHasNoLineToHold` pin the routes as open.

## Follow-up

Settle these before live mode, when a false can move real money. A declared link between the condition and the write it clears would close most of them.
