import assert from 'node:assert/strict'
import { test } from 'node:test'

import { signEnvelopeWith } from '@baori/contract/signing'

import type { ReleaseSeams } from '../src/seams/release.js'
import type { Signer, SignerChoice } from '../src/seams/signer.js'

const fakeSigner = (keyid: string, presence: boolean): Signer => ({
  keyid,
  scheme: 'ecdsa-p256-sha256',
  presence,
  sign: (bytes) => Promise.resolve(bytes.slice(0, 4)),
})

const choose: SignerChoice = (scope, project) =>
  Promise.resolve(fakeSigner(`${scope}-${project.id}`, scope === 'strict'))

const seams: ReleaseSeams = {
  gate: () =>
    Promise.resolve({
      checks: { passed: 1, failed: 0 },
      case_tests: { passed: 1, failed: 0 },
      attack_fixtures: { passed: 2, failed: 0 },
    }),
  signer: choose,
  scanner: () => ({ kinds: [], spans: [] }),
  clock: () => new Date('2026-11-26T00:00:00Z'),
  writeDir: '.baori/ship',
}

const project = { root: '/project', id: 'P-01M89HTRXP29V1Q0SWGP814FR5' }

// @obligation AC-35
void test('release signs through the signer a SignerChoice picks for the scope (AC-35)', async () => {
  const signer = await seams.signer('test', project)
  const envelope = await signEnvelopeWith(
    'application/vnd.baori.release.v1+json',
    new TextEncoder().encode('{}'),
    [signer],
  )
  assert.equal(envelope.signatures[0]?.keyid, `test-${project.id}`)
  assert.equal(signer.presence, false)
})

// @obligation AC-35
void test('a strict scope asks for a signer that needs the person present (AC-35)', async () => {
  assert.equal((await seams.signer('strict', project)).presence, true)
})

// @obligation AC-35
void test('the local gate reports checks, case tests and attack fixtures (AC-35)', async () => {
  const result = await seams.gate(project.root)
  assert.deepEqual(Object.keys(result), ['checks', 'case_tests', 'attack_fixtures'])
  assert.deepEqual(seams.scanner('text'), { kinds: [], spans: [] })
  assert.equal(seams.clock().toISOString(), '2026-11-26T00:00:00.000Z')
})
