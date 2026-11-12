---
id: "TD-01M77V2H8TZ3VKBKMQQ11T1DQ6"
title: "RL-fed6 script exempts all of contract validate.ts; newAjv could feed runtime data unseen"
kind: "gap"
severity: "low"
status: "open"
files:
  - ".paqad/scripts/rules/baori/contract/006-ajv-all-errors.mjs"
  - "packages/contract/src/validate.ts"
found_in:
  change: "01M77P1C4PNSY5B1DHB9H1T52D"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "c0aee51e-6903-4ec4-9444-a380e68c7661"
created_at: "2026-11-12T12:17:43.683Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

The RL-fed6 script (.paqad/scripts/rules/baori/contract/006-ajv-all-errors.mjs) skips packages/contract/src/validate.ts as a whole file. newAjv there is exported, takes Options spread over allErrors: true, and lost its doc comment saying it is the declaration Ajv. A runtime-data validator built from newAjv(), or added to validate.ts, would carry allErrors and the script would not see it. Today every newAjv consumer is a declaration check* function (checkEvent has no caller in packages/*/src). Follow-up: restore a doc comment that newAjv is declaration-only, and narrow the exemption to the newAjv body or to an allow-comment instead of the whole file.
