---
id: "TD-01M7M5YJGC5KAMP4FJ44KYC6QB"
title: "No real published outside package is listed yet; the publishing rail is proven only on a fixture"
kind: "follow-up"
severity: "low"
status: "open"
files:
  - "docs/launch-scope.md"
  - "verified-packages.json"
found_in:
  change: "01M7JBAX5RWZFGGSB40TD4Q4SG"
  issue: null
  stage: null
found_by: "paqad-development"
session: "54fd3b33-3a71-4d54-8c2f-a2d80a89245e"
created_at: "2026-11-17T07:18:41.392Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The L7 publishing rail is proven end to end on a test fixture: a fixture package outside the workspace is packed, its entry is added to verified-packages.json, and listing:check holds it. No real published outside package is listed in verified-packages.json yet. Every listed package today is one of the repository's own connector packages.

Ruling D-01M7JCF4YGGJZDD6CQWSV9D219 (owner, 16 November 2026) counts the fixture proof as done for change 01M7JBAX5RWZFGGSB40TD4Q4SG, and a real outside package is listed later.

## Fix

When an outside author publishes a package that passes the conformance suite, run `npm run listing:add` for it, commit the entry, and close this item naming the package and version.
