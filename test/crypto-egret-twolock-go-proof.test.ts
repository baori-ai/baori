// @obligation AC-26 AC-68
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const chain = (name: string): string => `internal/egret/chain/${name}`
const gate = (name: string): string => `internal/egret/gate/${name}`

void test(
  'AC-26: an audit record that stores a request carries both locks over the record',
  goProof(chain('TestAC26AnAuditRecordThatStoresARequestCarriesBothLocks')),
)

void test(
  'AC-26: a record that stores a request is never written with one lock, and a cut or changed line is refused',
  goProof(chain('TestAC26ARecordThatStoresARequestIsNeverWrittenWithOneLock')),
)

void test(
  'AC-26: a stored record is read by generation',
  goProof(chain('TestAC26ARecordIsRefusedUnderAnotherGeneration')),
)

void test(
  'AC-68: an Egret statement verifies by generation under pinned key records',
  goProof(gate('TestAC68AStatementVerifiesByGeneration')),
)

void test(
  'AC-68: a rotation of key records moves whole generations',
  goProof(gate('TestAC68ARotationMovesWholeGenerations')),
)

void test(
  'AC-68: a customer single-lock statement is stored with both Baori locks naming its key id',
  goProof(gate('TestAC68AACustomerSingleLockStatementIsStoredWithBothBaoriLocks')),
)

void test(
  'AC-68: a statement no listed key signed is not stored',
  goProof(gate('TestAC68AStatementNoListedKeySignedIsNotStored')),
)
