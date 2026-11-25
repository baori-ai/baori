---
id: "TD-01M89TWNDP95679PAZXB2CVTXB"
title: "Desired state trust policy envelope is carried but never verified or digest-checked by the runtime"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "runtime/internal/egret/apply/apply.go"
  - "runtime/internal/egret/desired.go"
found_in:
  change: "01M89HTRXP29V1Q0SWGP814FR5"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "b6c4389a-1d9b-456a-94bc-0fccf4be598a"
created_at: "2026-11-25T17:08:41.951Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

Desired state v1 carries the current signed trust policy envelope with its digest (FR-12, runtime/internal/egret/desired.go:17, TrustPolicyRef). The runtime never verifies that envelope (payload type application/vnd.baori.trust-policy.v1+json, dsse.PayloadTypeTrustPolicy is declared but unused) and never checks that its digest matches the envelope bytes or the policy last accepted. apply.Pipeline.desired (runtime/internal/egret/apply/apply.go) applies the desired state without reading it. The spec rationale says the receiver checks it matches the current trust policy; nothing does yet.

## Fix

When trust policy enforcement lands (C10 consumer, later Phase I item): verify the envelope under the pinned keys with dsse.PayloadTypeTrustPolicy, check sha256 of the exact envelope bytes equals the carried digest, and refuse the desired state (Signature class) on a mismatch. Until then, say in docs/decisions-during-build.md that the runtime carries but does not read it.
