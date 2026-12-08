// @obligation AC-27 AC-67
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

import { CryptoRefusal } from '../packages/contract/src/crypto/suite.js'
import { shippedTwoLock } from '../packages/contract/src/crypto/twolock.js'
import type { KeyRecord, Signature } from '../packages/contract/src/crypto/types.js'
import { pae } from '../packages/contract/src/signing/dsse.js'

import { goProof } from './go-proofs/runner.js'

const dsse = (name: string): string => `internal/dsse/${name}`

interface TwoLockKit {
  keys: KeyRecord[]
  cases: {
    name: string
    want: 'pass' | 'refused'
    generation?: string
    now: string
    envelope: { payloadType: string; payload: string; signatures: Signature[] }
  }[]
}

const kitUrl = new URL(
  '../packages/contract/conformance/signing/two-locks/cases.json',
  import.meta.url,
)

void test('AC-27: Node gives every two-lock case of the shared kit its verdict', () => {
  const kit = JSON.parse(readFileSync(kitUrl, 'utf8')) as TwoLockKit
  assert.ok(kit.cases.length >= 12)
  const rule = shippedTwoLock()
  for (const one of kit.cases) {
    const payload = pae(
      one.envelope.payloadType,
      new Uint8Array(Buffer.from(one.envelope.payload, 'base64')),
    )
    const check = {
      keys: kit.keys,
      payload,
      sigs: one.envelope.signatures,
      now: new Date(one.now),
    }
    if (one.want === 'refused') {
      assert.throws(() => rule.verify(check), CryptoRefusal, one.name)
    } else {
      assert.deepEqual(rule.verify(check), { generation: one.generation }, one.name)
    }
  }
})

void test(
  'AC-27: Go gives every two-lock case of the shared kit its verdict through DSSE',
  goProof(dsse('TestAC27TheTwoLockCasesPassInGoThroughDSSE')),
)

void test(
  'AC-27: the kit request cases stay one ECDSA P-256 lock in Go',
  goProof(dsse('TestAC27RequestCasesStayOneECDSALock')),
)

void test(
  'AC-67: the DSSE signer of a long-lived document signs every lock of one generation',
  goProof(dsse('TestAC67TheLockSignerSignsEveryLockOfOneGeneration')),
)

void test(
  'AC-67: the DSSE signer refuses a generation that is not whole',
  goProof(dsse('TestAC67TheLockSignerRefusesAGenerationThatIsNotWhole')),
)

void test(
  'AC-67: the DSSE verifier follows the two-lock rule',
  goProof(dsse('TestAC67TheVerifierFollowsTheTwoLockRule')),
)

void test(
  'AC-67: a key of an unknown algorithm refuses the whole envelope in DSSE',
  goProof(dsse('TestAC67AKeyOfAnUnknownAlgorithmRefusesTheEnvelope')),
)

void test(
  'AC-67: VerifyBundle names the locks of the generation that passed',
  goProof(dsse('TestAC67VerifyBundleNamesTheLocksOfTheGenerationThatPassed')),
)

void test(
  'AC-67: the one-signature rule is never used for a long-lived document',
  goProof(dsse('TestAC67TheOneSignatureRuleIsNeverUsedForALongLivedDocument')),
)

void test(
  'AC-67: SchemeOfAlgorithm and VerifyUnder know ml-dsa-65',
  goProof(dsse('TestAC67DSSEKnowsMLDSA65')),
)

void test(
  'AC-67: Fits matches lock keys to their own scheme',
  goProof(dsse('TestAC67FitsMatchesLockKeysToTheirOwnScheme')),
)

void test(
  'AC-67: two-lock key sets are built only from whole key records',
  goProof(dsse('TestAC67LockKeySetsAreBuiltOnlyFromWholeKeyRecords')),
)
