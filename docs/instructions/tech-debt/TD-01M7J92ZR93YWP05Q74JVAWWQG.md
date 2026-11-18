---
id: "TD-01M7J92ZR93YWP05Q74JVAWWQG"
title: "Approval screen does not show a write's recipients, invitees and fixed From unless the plan's shows names them (RL-64eb)"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "packages/view/src/components/panel/card/ApprovalCard.tsx"
  - "runtime/internal/connections/defaults.go"
  - "runtime/internal/engine/approval.go"
found_in:
  change: "01M7H5NJDFVGMHQFPPWV7AS9N9"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "7e1c3dda-9c37-4eaa-b355-2c187a78ae4a"
created_at: "2026-11-16T13:35:02.876Z"
reopened_at: null
issue: null
closed_reason: "Fixed in change 01M7MPMBCM2785WXAR4ZGSHGY9: every write that addresses people declares addresses and sender as package data, the guard lays From, To, Cc, Bcc, Reply-To and Invitees over the shown values under baori.addressees, and console, Slack and Teams show them first. Proven by TestTD01M7J92ZR9AC1AMailApprovalWithNoShowsNamesItsRecipientsAndTheFixedFrom (AC-1), which replaces the pinning test, and approval-card-{console,slack,teams}-shows-addressees-when-shows-omits (AC-1, AC-2, AC-3)."
---

## What

## What

RL-64eb says the approval screen shows every outward effect of a write: who receives it or is invited, the fixed From address, and whether a reply is public, and the model cannot set the sender.

Today the guard holds only part of it:

- Holds: the sender is fixed. `runtime/internal/connector/mail/smtp.go:41` sends from the connection's `From`, whatever the input says (`TestAC32ASendMailWaitsForItsBoundApprovalWhateverTheMailSaysAndIsSentOnceFromTheFixedAddress`).
- Holds: a const-with-title field is labelled on the approval, so a public reply and an invitation to every guest say so (`runtime/internal/connections/defaults.go:79` `Labelled`; `TestAC19APublicReplySaysSoOnTheApprovalAndIsSentPublic`, `TestAC8TheEventApprovalSaysEveryGuestIsInvitedAndBindsSendUpdatesAll`).
- Gap: the recipients (`to`, `cc`), the invitees (`attendees`) and the fixed From address are shown only when the plan's approval `shows` names them. The guard does not add them itself, so an approval with no `shows` sends mail to people the screen never names (`runtime/internal/engine/approval.go:210` `newApproval` keeps the plan's shown values; `packages/view/src/components/panel/card/ApprovalCard.tsx:40` and `runtime/internal/channels/card.go:94` render only those).

## Why deferred

Closing it needs a contract for which input fields of a write are outward effects (a schema mark on the connector tool, or a per-driver list), the guard laying them and the connection's From over the shown values the way `Labelled` does, and the view and chat cards showing them. That is a feature across the contract, the guard, the connectors and the view, out of scope for a rules-alignment change.

## Pinned

`TestTD01M7J92ZR9RL64ebAMailApprovalWithNoShowsNamesNeitherTheRecipientsNorTheFixedFrom` in `runtime/internal/engine/email_write_test.go` pins today's behaviour; it must change when this is fixed.
