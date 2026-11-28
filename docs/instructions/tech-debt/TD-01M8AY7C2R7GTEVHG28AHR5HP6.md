---
id: "TD-01M8AY7C2R7GTEVHG28AHR5HP6"
title: "Builder egress CONNECT tunnel to the registry is opaque (publish or CDN-fronted exfiltration stays possible)"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/egret/builder/egress.go"
  - "runtime/internal/egret/builder/egressproxy/proxy.go"
  - "runtime/internal/egret/builder/egressproxy/session.go"
  - "runtime/internal/egret/builder/egressproxy/tls.go"
found_in:
  change: "01M8AC6S95V3XSHQQ23NN0TSVE"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "e7cdbc46-085d-4167-8bfc-a464b153c2f5"
created_at: "2026-11-26T03:26:12.853Z"
reopened_at: null
issue: null
closed_reason: "The builder proxy terminates TLS under a per-build CA made in memory and lets through only GET and HEAD of package metadata and tarballs on the registry; egressproxy TestAC18 to TestAC21 prove it."
---

## What

The builder sandbox's only network exit is a CONNECT proxy pinned to the npm registry host. The tunnel is opaque (TLS end to end), so build code can still publish to the registry or reach content fronted by the registry's CDN host. Not fixable by host pinning alone; needs a registry mirror or a TLS-terminating, path-aware proxy. Raised in review area 3 item 15 and the fix-area-3 handback.

## Closed (change 01M8GHKMM2QRQEVQD6NTV1MG49)

Ruling Q4 chose a TLS-terminating proxy over a mirror, so nobody runs a new service. The proxy (`runtime/internal/egret/builder/egressproxy`) is built on the Go standard library alone:

- Each build's proxy makes its own CA in memory when it starts (`tls.go`). The key is never marshalled, written or logged, the certificate may sign only for the registry name (a critical name constraint) and lasts two hours at most, and the key is zeroed and dropped when the proxy stops. Only the certificate leaves the proxy, as one `builder-proxy-ca` log line.
- The builder reads that certificate from the proxy's log, puts it at `/build/.ca/build-ca.pem` in the build's scratch (removed with the build) and points `npm_config_cafile`, `NODE_EXTRA_CA_CERTS`, `PIP_CERT`, `REQUESTS_CA_BUNDLE` and `SSL_CERT_FILE` at it (`egress.go`).
- A CONNECT to the registry is answered by the proxy itself with a leaf for the registry name, and each request inside is checked (`session.go`, `path.go`): only GET and HEAD of npm package metadata and tarballs and the pip simple index and files pass, with no query and no dot segment. Upstream, the proxy checks the real registry certificate against the system roots.
- Every other host, TLS name, Host header, method or path, and an upstream that fails its certificate check, is refused and logged as one `builder-host-refused` line with the build, host, method and path only, never a header, query or token. The build is told one sentence naming what it asked for.

Proofs: `TestAC18ProxyAllowsOnlyRegistryHostAndPaths`, `TestAC19RefusalLogCarriesNoSecrets`, `TestAC20RefusalIsShownInBuildOutput`, `TestAC21BuildCAIsInMemoryAndDestroyed`, through `test/builder-egress-go-acceptance.test.ts`.
