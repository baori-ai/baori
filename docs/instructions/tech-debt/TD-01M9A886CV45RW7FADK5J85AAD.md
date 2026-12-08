---
id: "TD-01M9A886CV45RW7FADK5J85AAD"
title: "Published packages depend on the unpublished contract, view and tokens with a star range, so npm install fails with a 404"
kind: "debt"
severity: "medium"
status: "open"
files:
  - "packages/baori/package.json"
  - "scripts/contract-pack/tag.mjs"
  - "scripts/npm-release.mjs"
found_in:
  change: "01M9A721SEN6ABMQN9MXP6G845"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "b7510934-bbe0-4ff0-b419-7afc80abd949"
created_at: "2026-12-08T07:17:53.138Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What is wrong

Every published `v<version>` release ships packages that depend on the unpublished contract pin path with a star range:
`baori`, `brain`, `mcp`, `signer`, the connectors and the model and storage adapters depend on `"@baori/contract": "*"`,
`baori` also depends on `"@baori/view": "*"`, and `@baori/view` depends on `"@baori/tokens": "*"`. Before launch the
held packages (`HELD_PACKAGES` in `scripts/contract-pack/tag.mjs`: contract, view and tokens) stay at 1.0.0 and
npm-release never publishes them (AF-D164, D-01M7WS5T4Q9PM1JPT92MCNRVFZ), so `npm install` of a published dependent
fails with a 404 on `@baori/contract`. The npm-release dry run that checks.yml runs cannot catch it: it packs and never
installs.

## Risk

A star range accepts any future version. Anyone with `@baori` publish rights, or a leaked CI publish token, could push
an `@baori/contract`, `@baori/view` or `@baori/tokens` version that every published dependent would then install. There is
no third-party name-squat risk: the `@baori` scope is ours.

## Fix at launch

When PRE_LAUNCH is turned off, publish the 1.0.0 set of contract, view and tokens, and replace every `"*"` range on them
with `"^1.0.0"`, so the published dependents install and only the 1.0 line resolves.
