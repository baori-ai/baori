// @obligation AC-7
// @obligation AC-8
// @obligation AC-30
// @obligation AC-31
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const secretfile = (name: string): string => `internal/egret/secretfile/${name}`

void test(
  'AC-7: every bad secret file is named in one refusal and no value',
  goProof(secretfile('TestAC7EveryBadSecretFileIsNamedInOneRefusalAndNoValue')),
)

void test(
  'AC-7: readable files and plain settings start',
  goProof(secretfile('TestAC7ReadableFilesAndPlainSettingsStart')),
)

void test(
  'AC-7: the connector stops before wire',
  goProof(secretfile('TestAC7TheConnectorStopsBeforeWire')),
)

void test(
  'AC-8: the erase salt honours its file form',
  goProof(secretfile('TestAC8EraseSaltHonoursItsFileForm')),
)

void test(
  'AC-30: a secret given twice refuses start',
  goProof(secretfile('TestAC30ASecretGivenTwiceRefusesStart')),
)

void test(
  'AC-31: the role and the external id are set together',
  goProof(secretfile('TestAC31TheRoleAndExternalIDAreSetTogether')),
)
