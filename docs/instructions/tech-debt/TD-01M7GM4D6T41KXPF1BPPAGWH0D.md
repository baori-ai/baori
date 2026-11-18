---
id: "TD-01M7GM4D6T41KXPF1BPPAGWH0D"
title: "Registering a webhook and its events with the vendor is a manual step"
kind: "follow-up"
severity: "medium"
status: "closed"
files:
  - "docs/instructions/connectors/authoring.md"
  - "docs/instructions/webhooks/README.md"
found_in:
  change: "01M7G7Y3234VWCWP1MWFRS4H7P"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "7e1c3dda-9c37-4eaa-b355-2c187a78ae4a"
created_at: "2026-11-15T22:09:34.895Z"
reopened_at: null
issue: null
closed_reason: "Packages declare registration as data; baori connect registers Stripe through the guard behind the fence without duplicates, doctor shows state, drift and scope, and prints paste lines for every other vendor; proven by TestAC43TD01M7GM4DConnectRegistersWebhookWithoutDuplicate (AC-43). Vendor APIs the recipe does not fit are filed as follow-up."
---

## What

## What

Connector packages declare the events their vendors send, and a route subscribes to them with `.on`, but telling the vendor to send them is still done by hand: subscribing the HubSpot app, creating the Zendesk webhook, choosing the GitHub webhook's events or adding the Stripe endpoint, each pointed at `POST /webhooks/<source>`. A subscription in `entries/` that the vendor was never told about starts nothing and says nothing. Each package's README and `docs/instructions/webhooks/README.md` describe the manual step. Filed by the owner's ruling D-01M7G91M9XVY5PDXRTRZ0XJKZQ when TD-01M75WAAN0CK93VPY07MDTYH2X was closed.

Fix: let a package declare how its vendor registers a webhook, and register or check the subscriptions a build names, behind the fence.
