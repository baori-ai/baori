// @obligation AC-22
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const standin = (name: string): string => `cmd/standinegret/${name}`

void test(
  'AC-22: the stand-in batch has the chain Egret hashes',
  goProof(standin('TestAC22TheStandInBatchHasTheChainEgretHashes')),
)

void test(
  'AC-22: the stand-in sends a valid batch, then the same, then a broken chain',
  goProof(standin('TestAC22TheStandInSendsAValidBatchThenTheSameThenABrokenChain')),
)

void test(
  'AC-22: the stand-in keeps the confirmation the connector sends back',
  goProof(standin('TestAC22TheStandInKeepsTheConfirmationTheConnectorSendsBack')),
)

void test(
  'AC-22: the stand-in says whether the confirmation verifies under the server key',
  goProof(standin('TestAC22TheStandInSaysWhetherTheConfirmationVerifies')),
)
