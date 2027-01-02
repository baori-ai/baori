import assert from 'node:assert/strict'
import { test } from 'node:test'

import { ciLine, ciRefusalLine } from '../src/release/ci/ci-line.js'

// @obligation AC-34
void test('AC-34: a refusal that is not an error still gives one JSON line with the sign code', () => {
  assert.deepEqual(JSON.parse(ciRefusalLine('the signer stopped')), {
    ok: false,
    code: 'release-sign-failed',
    message: 'the signer stopped',
  })
})

const signedBy = (signer: Parameters<typeof ciLine>[1]['signer'] & object): unknown =>
  JSON.parse(ciLine({ environment: 'staging' }, { signer }))

void test('AC-40: the line of a keyless and of a stored-key release holds its signer and says nothing about locks', () => {
  const ok = { ok: true, environment: 'staging' }
  assert.deepEqual(signedBy({ kind: 'keyless', identity: 'ci' }), {
    ...ok,
    signer: 'keyless',
    identity: 'ci',
  })
  const stored = { keyid: 'k', reason: 'why' }
  assert.deepEqual(signedBy({ kind: 'stored-key', ...stored }), {
    ...ok,
    signer: 'stored-key',
    ...stored,
  })
})
