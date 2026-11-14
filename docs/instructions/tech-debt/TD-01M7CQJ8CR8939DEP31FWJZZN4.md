---
id: 'TD-01M7CQJ8CR8939DEP31FWJZZN4'
title: 'baori.config.ts env reads made through an imported helper are not named by the build'
kind: 'gap'
severity: 'low'
status: 'open'
files:
  - 'packages/baori/src/compile/config/project-config.ts'
found_in:
  change: '01M7B12G3D2SGPNPD302FMZSTN'
  issue: null
  stage: 'review'
found_by: 'paqad-review'
session: 'ff3200d6-896d-4fa8-ad9c-7d4b5dbee0a5'
created_at: '2026-11-14T09:52:36.735Z'
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

packages/baori/src/compile/config/project-config.ts:16-28 attributes an env read to baori.config.ts by stack frame. A read made in a helper module that baori.config.ts imports is not attributed, so the build does not stop naming it; the helper silently gets undefined.

## Effect

No secret leaks (the env is empty), but FR-12's named build error is missed for indirect reads and the config differs from what the developer expects.

## Fix direction

Count every read during the import except those made by Node's loader, or refuse any read at all.
