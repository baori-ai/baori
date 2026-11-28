---
id: "TD-01M8AY7HKYVJ9XT5BY6H8D8V1V"
title: "Host reachability through the build network gateway depends on the Docker engine version"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/egret/builder/egress.go"
  - "runtime/internal/egret/engine/network.go"
found_in:
  change: "01M8AC6S95V3XSHQQ23NN0TSVE"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "e7cdbc46-085d-4167-8bfc-a464b153c2f5"
created_at: "2026-11-26T03:26:18.283Z"
reopened_at: null
issue: null
closed_reason: "The builder no longer trusts the engine version: before any source goes into the build sandbox it probes, from a container on the build network, every gateway address (IPv4 and IPv6) and the host-gateway name on 8444, 2375 and 2376, and refuses with builder-host-reachable when any connection completes, when a probe cannot run or finish, or when the network names no gateway; a refused connection or a timeout lets the build go on. CreateNetwork also asks for isolated gateway modes where the engine accepts them. Tests: test/build-network-isolation-go-acceptance.test.ts (AC-33, AC-34, LW-13); runtime/internal/egret/builder/host_reach_test.go and runtime/internal/egret/engine/network_isolation_test.go."
---

## What

The build network is a Docker Internal bridge. Whether a container on it can reach the host through the bridge gateway IP (connector 8444, a daemon TCP port) depends on the Docker engine version. Must be checked on the target engine before production use, and a firewall rule added if reachable. Raised in review area 3 item 15 and the fix-area-3 handback.
