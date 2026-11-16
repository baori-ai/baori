---
id: "TD-01M7HC2N4Q6S8V0X2Z4B6D8F0H"
title: "A HubSpot delivery of several events starts one run that follows the first event"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/door/webhook.go"
  - "examples/lead-follow-up/app/sales/agents/follow-up/FollowUp.ts"
found_in:
  change: "01M7FB69RZFS5C15TF5A2AVE03"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ff3200d6-896d-4fa8-ad9c-7d4b5dbee0a5"
created_at: "2026-11-15T13:00:00.000Z"
reopened_at: null
issue: null
closed_reason: "The lead follow-up webhook subscribes to contact.creation with .on, so a HubSpot delivery of several events starts one run per event and a replay starts none; proven by AC-22, AC-47 in test/lead-follow-up-play.test.ts and TestAC46AReplayedDeliveryStartsNothingAndAnswersTheFirstRunIDsMarkedReplayed in runtime/internal/server/door_events_test.go."
---

## What

HubSpot batches up to 100 events in one signed delivery. The door joins their unique event ids into one delivery id and starts one run with `{ events }`; the lead follow-up agent follows the first event and the rest start nothing. So when several leads arrive in one burst, HubSpot sends them in one delivery and every lead after the first is dropped: no follow-up is drafted for it and nothing says so. Raised to medium in review for that reason. A redelivery of the same batch is still one run. Pinned by `test/lead-follow-up-play.test.ts` (AC-22: a signed delivery of two contact events starts one run, which follows the first event only) and TestAC22AVerifiedArrayStartsOneRunPerIDAndARepeatedIDCountsOnce.

Fix: start one run per event id, each with its own delivery id, once connector event triggers are a general feature.
