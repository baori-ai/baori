---
id: "TD-01M6JRYQEAH4A3RCK3G3GXXKZA"
title: "A refusal in a parallel is lost when a sibling failed first"
kind: "bug"
severity: "low"
status: "open"
files:
  - "runtime/internal/engine/group.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T07:56:38.720Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

A guard refusal loses its meaning when a sibling in the same parallel failed first. `runParallel` keeps only the first failure (runtime/internal/engine/group.go:26-29), and `outcome.refused` of a later child is dropped in `merged`. Probed on ad4e3e2: `sub{large, par{a, refund}}` with `sub` optional; `a` fails first, `sub.par.refund` is refused with approval.refused, then `sub` counts as an optional failure and the next write `after` is sent, run completed. A refused step otherwise always fails the run, whatever optional says (step.go:176), save that it parks after an attempt with no usable answer. With a group fallback, FR-10 and INV-3 would be broken too.

## Why it is not a fix for this change

The refused write itself is not sent, so no write goes out against its approval; each later write is still checked on its own. It needs a parallel holding a bound write, inside an optional sub-agent, with a sibling failing first.

## Follow-up

Let a refused child win in `merged`, so the group ends refused whichever child ended first.
