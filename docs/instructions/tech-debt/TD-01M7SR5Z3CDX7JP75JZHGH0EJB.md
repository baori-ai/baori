---
id: "TD-01M7SR5Z3CDX7JP75JZHGH0EJB"
title: "B17 the scale test is not built: baori test --scale and the guard scale settings"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "docs/design/remaining-build.md"
found_in:
  change: "01M7SDBKYCKCMDCRE2N459BAF0"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "a3408c4e-29f6-489c-a98a-26cbfeb1a09e"
created_at: "2026-11-19T11:13:30.190Z"
reopened_at: null
issue: null
closed_reason: "Opened too early: B17 is left for the next development dispatch of this change, not dropped."
---

## What

B17 (the scale test) is not built in this change: guard --page-size, shuffled lanes under test-fast, baori test --scale fed by scale/<agent>.json with forced restarts, early and twice ticket answers and the warning for reads outside connectors, and the scale acceptance on a fixture project (acceptance 4 at 10,000 items, 16). The development stage ran out of turns after B16 and section 8.5 in part.
