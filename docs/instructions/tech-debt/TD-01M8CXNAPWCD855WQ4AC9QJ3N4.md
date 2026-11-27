---
id: "TD-01M8CXNAPWCD855WQ4AC9QJ3N4"
title: "Tests leave tmp-egret-* folders under packages/baori/test/__fixtures__, which feed false duplication rows"
kind: "debt"
severity: "low"
status: "open"
files:
  - "packages/baori/test/__fixtures__"
found_in:
  change: "01M8C40D2S6ANM5SDXQ5VNPSYS"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "d6cd7b21-78d2-4755-b62d-c4cfa48d91a6"
created_at: "2026-11-26T21:54:50.650Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

packages/baori/test/__fixtures__ holds about 50 leftover `tmp-*` and `tmp-egret-*` folders from earlier test runs. They are gitignored (.gitignore:24 `**/test/__fixtures__/tmp-*/`) so nothing ships, but some test does not remove its temp project on exit, and the paqad duplication detector reads them: 26 deterministic duplication rows of change 01M8C40D2S6ANM5SDXQ5VNPSYS matched packages/baori/test/__fixtures__/tmp-egret-623xMO/.baori/trust/trust-policy.json, a copy a test wrote of the example trust policy.
Fix: find the tests that make `tmp-egret-*` folders under __fixtures__ and remove them in an after hook (or make them under os.tmpdir()), and exclude `**/__fixtures__/tmp-*` from the duplication scan.
