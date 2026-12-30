import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const approval = (name: string): string => `internal/store/approval/${name}`
const server = (name: string): string => `internal/server/${name}`
const deploy = (name: string): string => `cmd/deploy/${name}`

void test(
  'AC-18: an estimate checks the access and creates, attaches and deploys nothing',
  goProof(
    deploy('TestAC18AnEstimateCreatesAttachesAndDeploysNothing'),
    deploy('TestAC18AServerEstimateWritesNoState'),
  ),
)

void test(
  'AC-19: a refused value is written as JSON, whichever rule refuses it',
  goProof(approval('TestAC19ARefusedValueIsWrittenAsTheJSONThePersonSent')),
)

void test(
  'AC-19: an input refusal starts with the sentence the documents give',
  goProof(server('TestAC19AnInputRefusalReadsAsTheDocumentsSay')),
)
