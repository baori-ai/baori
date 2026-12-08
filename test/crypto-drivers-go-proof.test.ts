// @obligation AC-7
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const drivers = (name: string): string => `internal/cryptojob/drivers/${name}`
const jobs = (name: string): string => `internal/cryptojob/${name}`

void test(
  'AC-7: every Go driver passes the shared harness (round trip, wrong key, tampered message, other algorithm)',
  goProof(drivers('TestAC7EveryDriverPassesTheHarness')),
)

void test(
  'AC-7: the Go drivers match their published test vectors',
  goProof(drivers('TestAC7DriversMatchTheirStandards')),
)

void test(
  'AC-7: ML-DSA-65 signs as pure ML-DSA with an empty context',
  goProof(drivers('TestAC7MLDSAIsPureWithAnEmptyContext')),
)

void test(
  'AC-7: the registry refuses a duplicate driver name',
  goProof(drivers('TestAC7RegistryRefusesADuplicate')),
)

void test(
  'AC-7: the signing jobs round trip each long-lived lock and refuse wrong and tampered input',
  goProof(jobs('TestAC7SignAndVerifyEachLongLivedLock')),
)

void test(
  'AC-7: the signing jobs refuse a key of another algorithm',
  goProof(jobs('TestAC7KeyOfAnotherAlgorithmIsRefused')),
)

void test(
  'AC-7: the sealing job writes and opens the tagged format and refuses a moved value',
  goProof(jobs('TestAC7SealAndOpenTheTaggedFormat')),
)

void test(
  'AC-7: the sealing job opens legacy values only until the end date',
  goProof(jobs('TestAC7LegacyValuesOpenUntilTheEndDate')),
)
