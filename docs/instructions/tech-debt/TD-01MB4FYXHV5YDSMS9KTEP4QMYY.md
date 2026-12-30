---
id: "TD-01MB4FYXHV5YDSMS9KTEP4QMYY"
title: "compliance.markOutput has no effect: generated output carries no mark"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "packages/baori/src/compile/disclosure/settle.ts"
  - "packages/contract/schema/agent.json"
found_in:
  change: "01MB37BD0HW1KNX762YG2NNEKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "8999002a-ace6-41fe-855f-2c75d5ae4d18"
created_at: "2026-12-30T22:08:34.767Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What is wrong

`compliance.markOutput` in agent.yaml is accepted and has no effect. The build says so in one line, and no page claims otherwise. Marking what an agent makes, so a machine can tell it was generated, is the other half of what the EU AI Act asks of generated content, and Baori does none of it.

## What would close it

A ruling on which mark each kind of output carries (text, image, document), then one place that adds it, with a test that a marked output is still read by its receiver.
