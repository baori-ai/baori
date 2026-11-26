---
id: "TD-01M8AY7C2R7GTEVHG28AHR5HP6"
title: "Builder egress CONNECT tunnel to the registry is opaque (publish or CDN-fronted exfiltration stays possible)"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "runtime/internal/egret/builder/egress.go"
found_in:
  change: "01M8AC6S95V3XSHQQ23NN0TSVE"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "e7cdbc46-085d-4167-8bfc-a464b153c2f5"
created_at: "2026-11-26T03:26:12.853Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

The builder sandbox's only network exit is a CONNECT proxy pinned to the npm registry host. The tunnel is opaque (TLS end to end), so build code can still publish to the registry or reach content fronted by the registry's CDN host. Not fixable by host pinning alone; needs a registry mirror or a TLS-terminating, path-aware proxy. Raised in review area 3 item 15 and the fix-area-3 handback.
