---
id: "TD-01M8AY7HKYVJ9XT5BY6H8D8V1V"
title: "Host reachability through the build network gateway depends on the Docker engine version"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "docker/compose.yaml"
found_in:
  change: "01M8AC6S95V3XSHQQ23NN0TSVE"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "e7cdbc46-085d-4167-8bfc-a464b153c2f5"
created_at: "2026-11-26T03:26:18.283Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

The build network is a Docker Internal bridge. Whether a container on it can reach the host through the bridge gateway IP (connector 8444, a daemon TCP port) depends on the Docker engine version. Must be checked on the target engine before production use, and a firewall rule added if reachable. Raised in review area 3 item 15 and the fix-area-3 handback.
