// @obligation AC-29
// @obligation AC-30
// @obligation AC-31
// @obligation AC-32
// @obligation AC-33
// @obligation AC-34
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const store = (name: string): string => `internal/cryptojob/keystore/${name}`
const folder = (name: string): string => `internal/cryptojob/keystore/filestore/${name}`
const secrets = (name: string): string => `internal/cryptojob/keystore/awssm/${name}`
const fromEnv = (name: string): string => `internal/cryptojob/keystore/envimport/${name}`

void test(
  'AC-29: the key store has only Add, Announce, Get, List, Current and MarkRetired',
  goProof(store('TestAC29TheStoreHasOnlyTheSixAddOnlyMethods')),
)

void test(
  'AC-29: a second add of a known key id fails with ErrKeyExists and leaves the key unchanged',
  goProof(store('TestAC29AC30TheMemoryStoreKeepsASigningKeyOnceAndGatesIt')),
)

void test(
  'AC-29: a key file is written once with mode 0600 and only appended to',
  goProof(folder('TestAC29AKeyFileIsWrittenOnceWithMode0600AndOnlyAppended')),
)

void test(
  'AC-29: a key secret is made once with CreateSecret and marked by tags only',
  goProof(secrets('TestAC29AKeySecretIsCreatedOnceAndMarkedByTagsOnly')),
)

void test(
  'AC-29: the guard role may only create and tag key secrets, never put or delete them',
  goProof(secrets('TestAC29TheGuardRoleMayOnlyCreateAndTagKeySecrets')),
)

void test(
  'AC-30: before its announce time a new key is refused and the current key is used',
  goProof(store('TestAC30CurrentIsTheNewestAnnouncedGenerationOnePerAlgorithm')),
)

void test(
  'AC-31: a retired key keeps its valid-from and valid-to, and markers never move',
  goProof(store('TestAC31MarkersSettleOnTheEarliestAndAreNeverMoved')),
)

void test(
  'AC-32: the memory backend passes the shared conformance suite',
  goProof(folder('TestAC32TheMemoryBackendPassesTheConformanceSuite')),
)

void test(
  'AC-32: the folder backend passes the shared conformance suite',
  goProof(folder('TestAC32TheFolderBackendPassesTheConformanceSuite')),
)

void test(
  'AC-32: the Secrets Manager backend passes the shared conformance suite',
  goProof(secrets('TestAC32TheSecretsManagerBackendPassesTheConformanceSuite')),
)

void test('AC-32: each host gets its backend', goProof(store('TestAC32EachHostHasItsBackend')))

void test(
  'AC-33: the environment keys are imported once over two starts and old sealed data still opens',
  goProof(fromEnv('TestAC33TheEnvironmentKeysAreImportedOnceAndOldDataStillOpens')),
)

void test(
  'AC-33: a different key under an imported id stops start-up',
  goProof(fromEnv('TestAC33ADifferentKeyUnderAnImportedIDStopsStartUp')),
)

void test(
  'AC-33: start-up refuses an unwritable key folder or a missing key',
  goProof(folder('TestAC33StartUpRefusesAnUnwritableFolderOrAMissingKey')),
)

void test(
  'AC-34: no key store failure, print or log holds key material',
  goProof(store('TestAC34NoStoreFailureOrPrintHoldsKeyMaterial')),
)

void test(
  'AC-34: a refused Secrets Manager call names the key id only',
  goProof(secrets('TestAC34ARefusedCallNamesTheKeyIDOnly')),
)

void test(
  'AC-34: no import failure holds key material',
  goProof(fromEnv('TestAC34NoImportFailureHoldsKeyMaterial')),
)
