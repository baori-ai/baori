import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

// Workstream SD-02: Lambda scheduled wakes on the declared durable store.
const bootstrap = (name: string): string => `cmd/bootstrap/${name}`
const guard = (name: string): string => `cmd/guard/${name}`
const deploy = (name: string): string => `cmd/deploy/${name}`

// @obligation AC-7 SD-02
void test(
  'AC-7: serve and guard wake carry the declared store and --wakes eventbridge, never the memory store',
  goProof(bootstrap('TestAC7GuardAndWakeArgsCarryTheDeclaredStore')),
)

// @obligation AC-7 SD-02
void test(
  'AC-7: no bootstrap argument carries the store connection itself',
  goProof(bootstrap('TestAC7NoArgumentCarriesTheConnectionItself')),
)

// @obligation AC-7 SD-02
void test(
  'AC-7: the guard still refuses --wakes eventbridge on the memory store',
  goProof(guard('TestAC105EventBridgeWakesAreRefusedOnTheMemoryAndEmbeddedStores')),
)

// @obligation AC-8
void test(
  'AC-8: a Lambda image with no declared durable store is refused at deploy before anything changes',
  goProof(deploy('TestAC8LambdaWithoutDurableStoreIsRefusedAtDeploy')),
)

// @obligation AC-8
void test(
  'AC-8: an estimate, a removal and the server target are not checked for the store',
  goProof(deploy('TestAC8AnEstimateARemovalAndTheServerAreNotCheckedForTheStore')),
)
