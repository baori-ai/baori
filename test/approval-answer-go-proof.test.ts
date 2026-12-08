// @obligation AC-15
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

void test(
  'AC-15: the pending approval list carries agent, plan risk and due_at beside its existing fields',
  goProof('internal/server/TestAC15ThePendingListCarriesAgentRiskAndDueAt'),
)
