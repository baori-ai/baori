import assert from 'node:assert/strict'
import { test } from 'node:test'

import { checkStricter } from '../../contract/src/crypto/stricter.js'
import type { CryptoSetting, StricterResult } from '../../contract/src/crypto/types.js'
import { cryptoOf } from '../src/compile/config/project-config.js'
import { compile } from './__fixtures__/compile.js'

const check = (s: CryptoSetting): StricterResult => checkStricter(s)

void test('AC-74: a stricter setting in defineConfig is compiled into plan.json crypto', () => {
  // @obligation AC-74
  const compiled = cryptoOf({ crypto: { requestLocks: 2, rotation: { serverKey: '30d' } } }, check)
  assert.deepEqual(compiled, { requestLocks: 2, rotation: { serverKey: '30d' } })
})

void test('AC-74: no setting leaves plan.json without a crypto object', () => {
  // @obligation AC-74
  assert.equal(cryptoOf({}, check), undefined)
  assert.equal(cryptoOf(undefined, check), undefined)
  assert.equal(cryptoOf({ crypto: {} }, check), undefined)
})

void test('AC-74: a weaker value fails the build in one sentence', () => {
  // @obligation AC-74
  assert.throws(
    () => cryptoOf({ crypto: { rotation: { serverKey: '9999d' } } }, check),
    (e: Error) => /^baori\.config\.ts: .*longer than/u.test(e.message) && !e.message.includes('\n'),
  )
  assert.throws(() => cryptoOf({ crypto: 'x' as never }, check), /not a setting object/u)
})

void test('AC-74: the compiled plan carries the stricter crypto setting after the model callback', async () => {
  const plan = await compile('flows/defaults.ts', 'Defaulted', {
    config: { crypto: { requestLocks: 2 } },
  })
  assert.deepEqual(plan.crypto, { requestLocks: 2 })
  const keys = Object.keys(plan)
  assert.ok(keys.indexOf('crypto') > keys.indexOf('modelCallback'))
  assert.equal((await compile('flows/defaults.ts', 'Defaulted')).crypto, undefined)
})
