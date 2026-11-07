---
id: "TD-01M6T7668HF86BTY26DY0DJCHT"
title: "With the panel closed a long flow is a thin band with text near 8px at 1920"
kind: "debt"
severity: "low"
status: "open"
files:
  - "packages/view/src/diagram/stage/frame.ts"
found_in:
  change: "01M6SA4J054A0YTSTVKN5Q7YD9"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "620df404-ef12-466d-a085-ae73f6a2d49a"
created_at: "2026-11-07T05:20:04.343Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

The owner accepted this limit for now. With the panel closed the whole Refund drawing is fitted to the stage, including the right edge column of tools, so it is 2,464 by 560 units. That leaves a thin band across a tall stage, at a scale near 0.66 at 1920 wide, where 12px text draws near 8px, and near 0.40 at 1280, where it draws near 5px. Reading it means opening the panel or expanding the window. With the panel open the text is readable and the band stays thin, as what is on the stage at the hold fills 0.15 of its height at 1280 by 1080 and 0.29 at 1920 by 1080. The owner dropped the over-half measure from AC-51 on 7 November 2026 (D-01M6TE2KWV93CE06WA0Q4247TX), so the look rests on AC-47 and the owner's eyes.

## Fix later

Give the stage a layout that uses the stage's height, for example wrapping a long flow onto rows, and prove it with a walk measure of the text size. Layout stays out of the per-event path.
