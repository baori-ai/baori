---
id: "TD-01M75N51V1SEXHWX8P66NCJ2NN"
title: "API description tools and package tools other than a source's reads have no live HTTP executor"
kind: "follow-up"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/connector/caller.go"
  - "runtime/internal/engine/grant/tools.go"
found_in:
  change: "01M73DG3HB036NXEVMT0YRNKZG"
  issue: null
  stage: "documentation_sync"
found_by: "paqad-documentation-sync"
session: "9e15b4bd-9c21-4635-ba84-d4204c626de5"
created_at: "2026-11-11T15:55:45.853Z"
reopened_at: null
issue: null
closed_reason: "Closed by change 01M7D0XX05ZQK2KE6068BS0NDH: the guard calls API description and package tools live, read and write. Tests: TestAReadIsCalledLiveFromItsRequestBlockSignedInWithTheKeyTakenOut, TestAC12AnIdempotentWriteRetriedTwiceExecutesOnceWithOneKeyAndOneBody, TestAC13AStripeRefundDroppedAfterItExecutedIsAskedOnceMoreAndReplayed and TestAC19AC20AnApprovalGatedWriteReachesTheVendorAndReadsTheKeyOnlyAfterTheBoundApproval."
---

## What

Tools of an API description and of a connector package are generated, granted, approved and played on fakes. In live mode the guard refuses them with one sentence naming the connection and the tool, before any key is read and before any network contact (FR-48, D-01M73DWW1BKPPM7K1S2FHXK9YJ). The HTTP executor that would call them live is not built yet. MCP tools do call live through the guard.

Narrowed in change 01M7AASR0M80JFKT9BB2FXEVKX: the guard's executor (`runtime/internal/connector/http.go`) now calls a connector package's source tools live during a knowledge sync (the changes tool, the read tool and the export tool its source block names), from the compiled method and path, signed in as the package declares and inside the connection's hosts. A step on any package or API description tool, the write tools included, is still refused with `ErrNotBuilt` as before.

## Rating

Once re-rated as follow-up (feature) by the hardening sweep 2 re-triage on 14 November 2026 (FR-26): this is a feature still to build, not hardening debt. It stays open, with its severity unchanged.
