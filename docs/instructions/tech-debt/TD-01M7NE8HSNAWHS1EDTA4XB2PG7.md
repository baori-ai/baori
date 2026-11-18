---
id: "TD-01M7NE8HSNAWHS1EDTA4XB2PG7"
title: "Register webhooks through the vendor APIs the one-registration recipe does not fit"
kind: "follow-up"
severity: "low"
status: "open"
files:
  - "docs/modules/connectors/features/webhook-registration/technical.md"
found_in:
  change: "01M7MPMBCM2785WXAR4ZGSHGY9"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "54fd3b33-3a71-4d54-8c2f-a2d80a89245e"
created_at: "2026-11-17T19:03:11.382Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The webhook registration recipe lists, creates and updates one registration holding every event, signed with the connection's own key. Several vendors have a registration API that does not fit it, so their packages declare `manual` and `baori doctor` prints the paste lines: WooCommerce (POST /wp-json/wc/v3/webhooks, one topic per webhook), Telegram (setWebhook, one address per bot, nothing listed), Twilio (IncomingPhoneNumber smsUrl, per phone number), Shopify (webhookSubscriptionCreate, GraphQL, scope unconfirmed), and GitHub and Zendesk (repository hooks and the Webhooks API, on person sign-ins the guard holds no token of its own for). Findings read 17 November 2026, in docs/modules/connectors/features/webhook-registration/technical.md. Calendly and Airtable pages render by script and could not be read; re-read them.

Fix: extend the recipe (one registration per event, a set-address call, GraphQL) and register a person connection after its sign-in, then switch each package from manual to api.
