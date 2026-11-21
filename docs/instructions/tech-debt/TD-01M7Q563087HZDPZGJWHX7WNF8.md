---
id: "TD-01M7Q563087HZDPZGJWHX7WNF8"
title: "RL-0671: the B9a wakes are not yet proven in the layer 2 emulator"
kind: "follow-up"
severity: "low"
status: "closed"
files:
  - "runtime/internal/wakes/eventbridge/client.go"
found_in:
  change: "01M7Q30BH1NRF4DB1YE7SKVAWK"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "54fd3b33-3a71-4d54-8c2f-a2d80a89245e"
created_at: "2026-11-18T11:03:02.361Z"
reopened_at: null
issue: null
closed_reason: "Proven on the Floci layer 2 emulator by TestB9aWakesFireWithProcessStopped (runtime/internal/drivers/aws/emulator, dockerproofs): host, signing name, the literal scheduled-time attribute (fixed in wakes/eventbridge Input), a near at() and no checksum header."
---

## What

RL-0671: the B9a done-when, that approval reminders, escalations and deadlines, the budget-park stop, agent schedules and scheduled knowledge syncs keep happening through EventBridge Scheduler wakes while guard serve is stopped, is not yet proven in the layer 2 emulator. No scheduler emulator is in compose yet, so the EventBridge driver in runtime/internal/wakes/eventbridge is proven only against the in-process fake its tests start.

## What the emulator must re-check

- The endpoint host scheduler.<region>.amazonaws.com and the Signature Version 4 signing name scheduler.
- The <aws.scheduler.scheduled-time> context attribute in the target Input, filled as an RFC 3339 UTC instant.
- That the driver never needs a past at(): a time under a minute ahead is armed a minute from now.
- That a request with no x-amz-checksum-sha256 header is accepted.

## Pinned by

TestAC88TheDriverIsProvenOnlyAgainstTheInProcessFake in runtime/internal/wakes/eventbridge/pin_test.go, and AC-88 in test/wake-acceptance.test.ts, which holds this entry open.

## Fix

Add a scheduler emulator to the layer 2 compose, run the driver against it with BAORI_DRIVERS_AWS_ENDPOINT, and close this entry when the four checks above pass there.
