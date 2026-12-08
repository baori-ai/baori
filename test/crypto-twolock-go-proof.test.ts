// @obligation AC-20 AC-21 AC-22 AC-23 AC-24
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const twolock = (name: string): string => `internal/cryptojob/twolock/${name}`

void test(
  'AC-20: a key generation signs with one ECDSA P-256 and one ML-DSA-65 signature, each naming its key id',
  goProof(twolock('TestAC20SignAddsOneSignaturePerSuiteLockEachNamingItsKey')),
)

void test(
  'AC-20: signing refuses a generation that is not one whole set of locks',
  goProof(twolock('TestAC20SignRefusesAGenerationThatIsNotWhole')),
)

void test(
  'AC-20: licences carry both locks and a licence with one lock is refused',
  goProof(twolock('TestAC20LicencesCarryBothLocksAndOneLockIsRefused')),
)

void test(
  'AC-20: images Baori makes carry both locks',
  goProof(twolock('TestAC20BaoriImageSignaturesCarryBothLocks')),
)

void test(
  'AC-21: a generation whose two signatures verify passes and is named',
  goProof(twolock('TestAC21BothValidSignaturesPassAndNameTheGeneration')),
)

void test(
  'AC-22: the ML-DSA signature removed with an ECDSA-only label is refused',
  goProof(twolock('TestAC22RemovedMLDSAWithAnECDSAOnlyLabelIsRefused')),
)

void test(
  'AC-23: two generations with one valid signature each are refused',
  goProof(twolock('TestAC23TwoGenerationsWithOneValidSignatureEachAreRefused')),
)

void test(
  'AC-24: a key of an unknown algorithm refuses the whole envelope',
  goProof(twolock('TestAC24AKeyOfAnUnknownAlgorithmRefusesTheEnvelope')),
)

void test(
  'AC-21 AC-22 AC-23 AC-24: Go gives every verdict of the shared two-lock vectors',
  goProof(twolock('TestAC21AC22AC23AC24TheSharedTwoLockVectorsGiveEveryVerdict')),
)

void test(
  'AC-22 AC-23 AC-24: the image check refuses anything but both locks of one generation',
  goProof(twolock('TestAC22AC23AC24TheImageCheckRefusesAnythingButBothLocksOfOneGeneration')),
)
