---
id: "TD-01M7MG1TA2F8R40Y6B7PQRMAAH"
title: "Two WooCommerce deliveries in the same second share an id, so the second gets 422 and that order starts no run"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "packages/connector-woocommerce/README.md"
  - "runtime/internal/door/key.go"
found_in:
  change: "01M7JBAX5RWZFGGSB40TD4Q4SG"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "54fd3b33-3a71-4d54-8c2f-a2d80a89245e"
created_at: "2026-11-17T10:15:13.445Z"
reopened_at: null
issue: null
closed_reason: "Fixed in change 01M7MPMBCM2785WXAR4ZGSHGY9 group 2: WooCommerce deliveries and events are keyed on the resource id, the topic and date_modified_gmt, falling back to id and topic. Proved by TestTD01M7MG1TA2AC15WoocommerceSameSecondOrdersStartTwoRuns (AC-15) in runtime/internal/server/hint_repeat_test.go and TestTD01M7MG1TA2AC16ATopicWithoutDateModifiedFallsBackAndTwoEditsInOneSecondCollapse (AC-16) in runtime/internal/door/woocommerce_key_test.go."
---

## What

## What

WooCommerce makes `X-WC-Webhook-Delivery-ID` from the webhook id and the current second (runtime/internal/door/key.go:27 reads it as the delivery id). Two deliveries of one webhook in the same second, such as two different orders, share that id but carry different bodies. The guard's repeat check (`DeliveryRepeat`) sees a known id with another body and answers the second delivery HTTP 422 as another delivery with that id. WooCommerce counts the 422 as a failed delivery and does not resend it, so that order starts no run. It is the only id WooCommerce sends. The limit is stated in packages/connector-woocommerce/README.md, docs/modules/connectors/features/woocommerce/technical.md and docs/decisions-during-build.md. Possible fix: key the WooCommerce route on a body field, the resource id plus the topic, instead of the delivery header.
