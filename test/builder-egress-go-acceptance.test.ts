import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

// Workstream SD-06 (slice E): the builder's registry egress through a TLS-terminating proxy.
const proxy = (name: string): string => `internal/egret/builder/egressproxy/${name}`

// @obligation AC-18
void test(
  'SD-06 AC-18: the builder proxy lets only package fetches from the registry through and refuses every other host or path',
  goProof(proxy('TestAC18ProxyAllowsOnlyRegistryHostAndPaths')),
)

// @obligation AC-19
void test(
  'SD-06 AC-19: a refused request is logged with its build, host, method and path, never a header or token',
  goProof(proxy('TestAC19RefusalLogCarriesNoSecrets')),
)

// @obligation AC-20
void test(
  'SD-06 AC-20: a refused host or path is shown to the build as one sentence naming it and the registry',
  goProof(proxy('TestAC20RefusalIsShownInBuildOutput')),
)

// @obligation AC-21
void test(
  'SD-06 AC-21: the build CA key stays in memory, is never written or logged, and is destroyed at build end',
  goProof(proxy('TestAC21BuildCAIsInMemoryAndDestroyed')),
)
