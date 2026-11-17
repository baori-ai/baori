import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { checkConnector, checkConnections, explain } from '../src/index.js'

type Doc = Record<string, unknown>

const here = dirname(fileURLToPath(import.meta.url))
const telegram = (): Doc =>
  JSON.parse(
    readFileSync(join(here, '..', 'examples', 'connectors', 'connector-bot.json'), 'utf8'),
  ) as Doc
const keyed = (signIn: Doc): Doc => ({ ...telegram(), signIn })
const hooked = (webhook: Doc): Doc => ({
  ...telegram(),
  webhook: { ...(telegram().webhook as Doc), ...webhook },
})

void test('AC-24: a key sign-in may put the key in the address after a prefix, and names no header nor basic then', () => {
  const result = checkConnector(keyed({ kind: 'key', path: true, prefix: 'bot' }))
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  assert.equal(checkConnector(keyed({ kind: 'key', path: true })).ok, true)
  for (const change of [
    { header: 'X-Key' },
    { basic: true },
    { path: 'yes' },
    { prefix: 'bot/' },
  ]) {
    const signIn = { kind: 'key', path: true, prefix: 'bot', ...change }
    assert.equal(checkConnector(keyed(signIn)).ok, false, JSON.stringify(change))
  }
})

void test('AC-24: a compiled connection carries a key sign-in in the address', () => {
  const connection = {
    driver: 'bot',
    settings: {},
    env: [],
    signIn: { kind: 'key', path: true, prefix: 'bot' },
  }
  const result = checkConnections({ format: 1, connections: { bot: connection } })
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  const wrong = { ...connection, signIn: { kind: 'key', path: 'yes' } }
  assert.equal(checkConnections({ format: 1, connections: { bot: wrong } }).ok, false)
})

void test('AC-20: a secret-header webhook may name its header, and only it, hmac-sha256 or stripe name one', () => {
  const result = checkConnector(telegram())
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  for (const change of [{ encoding: 'hex' }, { prefix: 'sha256=' }, { timestamp: false }]) {
    assert.equal(checkConnector(hooked(change)).ok, false, JSON.stringify(change))
  }
  assert.equal(checkConnector(hooked({ signing: 'slack' })).ok, false)
  assert.equal(checkConnector(hooked({ signing: 'stripe' })).ok, true)
  assert.equal(checkConnector(hooked({ signing: 'stripe', encoding: 'hex' })).ok, false)
  assert.equal(checkConnector(hooked({ signing: 'hmac-sha256' })).ok, true)
})
