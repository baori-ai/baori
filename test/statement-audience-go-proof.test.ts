import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const egret = (name: string): string => `internal/egret/${name}`
const apply = (name: string): string => `internal/egret/apply/${name}`

// @obligation AC-70
void test(
  'AC-70: a statement for another server or project is refused statement-audience-mismatch',
  goProof(egret('TestAC70AStatementForAnotherServerOrProjectIsRefused')),
)

// @obligation AC-70
void test(
  'AC-70: an unset expected audience fails closed',
  goProof(egret('TestAC70AnUnsetExpectedAudienceFailsClosed')),
)

// @obligation AC-70
void test(
  'AC-70: the refusal reaches observed state and a statement for this server applies',
  goProof(apply('TestAC70AStatementForAnotherServerIsRefusedAndShown')),
)

// @obligation AC-70
void test(
  'AC-70: a pipeline with no audience refuses every statement',
  goProof(apply('TestAC70APipelineWithNoAudienceRefusesEveryStatement')),
)
