import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import type { ConnectorMetadata, ConnectorTool } from '@baori/contract'

import {
  accountInput,
  accountSettings,
  requireAccount,
} from '../src/connectors/package/account/package-account.js'
import { toolsOfPackage } from '../src/connectors/package/package-tools.js'

const repo = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const proofs = join(repo, 'runtime', 'internal', 'connector', 'testdata', 'twilio-tools.json')
const folder = join(repo, 'packages', 'connector-twilio')
const block = (
  JSON.parse(readFileSync(join(folder, 'package.json'), 'utf8')) as { baori: ConnectorMetadata }
).baori
const account = 'AC0123456789abcdef0123456789abcdef'
const built = (settings: Record<string, unknown> = { account }): Record<string, ConnectorTool> =>
  Object.fromEntries(
    toolsOfPackage('twilio', { name: '@baori/connector-twilio', folder, block }, settings),
  )
const accountOf = (tool: ConnectorTool | undefined): unknown =>
  (tool?.input as { properties: Record<string, unknown> }).properties.AccountSid

void test('AC-44: the Go live proofs run the three Twilio tools exactly as the build makes them', () => {
  const held = JSON.parse(readFileSync(proofs, 'utf8')) as { tools: Record<string, ConnectorTool> }
  assert.deepEqual(held.tools, built())
  assert.equal(Object.keys(held.tools).length, 3)
})

void test('AC-30: the reads are GETs and the SMS is a POST write that sends no idempotency key', () => {
  const tools = built()
  for (const name of ['get-message', 'list-messages']) {
    assert.equal(tools[`twilio/${name}`]?.access, 'read', name)
    assert.equal(tools[`twilio/${name}`]?.method, 'GET', name)
  }
  const sms = tools['twilio/send-sms']
  assert.equal(sms?.access, 'write')
  assert.equal(sms.method, 'POST')
  assert.equal(sms.path, '/Accounts/{AccountSid}/Messages.json')
  assert.equal(sms.request?.idempotency, undefined)
})

void test('AC-41: every tool reaches only the account its connection names', () => {
  const free = built({})
  for (const [name, tool] of Object.entries(built())) {
    const open = accountOf(free[name]) as object
    assert.equal(Object.hasOwn(open, 'const'), false, name)
    assert.deepEqual(accountOf(tool), { ...open, const: account, default: account }, name)
  }
})

void test('AC-41: a package whose paths name an account needs a plain account setting', () => {
  assert.deepEqual(accountSettings(block), ['account'])
  const without = (...names: string[]): ConnectorMetadata =>
    Object.fromEntries(
      Object.entries(block).filter(([name]) => !names.includes(name)),
    ) as unknown as ConnectorMetadata
  const unfixed = without('accountField')
  const plain = without('accountField', 'webhook')
  assert.deepEqual(accountSettings(plain), [])
  assert.deepEqual(accountSettings(unfixed), ['account'])
  requireAccount(block, 'twilio', { account })
  requireAccount(plain, 'twilio', {})
  requireAccount(unfixed, 'twilio', {})
  assert.throws(() => {
    requireAccount(unfixed, 'twilio', { account: '<account sid>' })
  }, /has an account that is not a plain vendor id/u)
  assert.throws(() => {
    requireAccount(block, 'twilio', { account: 'AC1/../x' })
  }, /has an account that is not a plain vendor id/u)
  for (const bad of [{}, { account: 42 }]) {
    assert.throws(() => {
      requireAccount(block, 'twilio', bad)
    }, /needs account/u)
  }
  const input = { type: 'object', properties: { Sid: { type: 'string' } } }
  assert.deepEqual(accountInput(block, { account }, input), input)
  assert.equal(accountInput(block, { account }, 'none'), 'none')
  assert.deepEqual(accountInput(block, { account }, { type: 'object' }), { type: 'object' })
})
