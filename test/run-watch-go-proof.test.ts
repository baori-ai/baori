import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const engine = (name: string): string => `internal/engine/${name}`

void test(
  'AC-53: each place that parks a run names a closed reason and a sentence',
  goProof(
    engine('TestAC53EachPlaceThatParksARunPassesTheContractCheck'),
    engine('TestAC53TheGuardRefusesAParkWithNoCodeItKnowsOrNoSentence'),
  ),
)
