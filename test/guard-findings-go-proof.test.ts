import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const deploy = (name: string): string => `cmd/deploy/${name}`

void test(
  'AC-18: an estimate checks the access and creates, attaches and deploys nothing',
  goProof(
    deploy('TestAC18AnEstimateCreatesAttachesAndDeploysNothing'),
    deploy('TestAC18AServerEstimateWritesNoState'),
  ),
)
