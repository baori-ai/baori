import assert from 'node:assert/strict'
import { test } from 'node:test'

import { ciRefusalLine } from '../src/release/ci/ci-line.js'

// @obligation AC-34
void test('AC-34: a refusal that is not an error still gives one JSON line with the sign code', () => {
  assert.deepEqual(JSON.parse(ciRefusalLine('the signer stopped')), {
    ok: false,
    code: 'release-sign-failed',
    message: 'the signer stopped',
  })
})
