import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const contract = (name: string): string => `internal/contract/${name}`

void test(
  'AC-55: Go gives every gate request sample the verdict TypeScript gives',
  goProof(
    contract('TestAC55EveryGateRequestSampleGetsTheVerdictOfItsFile'),
    contract('TestAC55AGateRequestLivesAtMostThreeHundredSeconds'),
  ),
)
