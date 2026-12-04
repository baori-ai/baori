import assert from 'node:assert/strict'
import { readFileSync, statSync } from 'node:fs'
import { join } from 'node:path'
import { after, test } from 'node:test'

import type { CatalogCode } from '../src/index.js'
import { callTool, listTools } from '../src/connectors/mcp/guard-mcp.js'
import { failing, fakeMcp, listed, search } from './connectors/support.js'
import { refuses } from './__fixtures__/compile.js'

const fake = fakeMcp()
after(fake.drop)

void test('the seam lists tools through the guard, with the key in that child only (INV-1)', async () => {
  fake.answers({ 'list tracker': listed(search) })
  const listing = await listTools(fake.guard({ TRACKER_TOKEN: 'fake-key' }), 'tracker')
  assert.equal(listing.protocol, '2025-06-18')
  assert.deepEqual(listing.tools, [search])
  const seen = fake.seen().at(-1)
  assert.equal(seen?.verb, 'list')
  assert.equal(seen.file, join(fake.scratch, 'connections.json'))
  assert.deepEqual(seen.env, { TRACKER_TOKEN: 'fake-key' })
  assert.equal(process.env.TRACKER_TOKEN, undefined)
})

void test('the seam calls one tool once, with its input as JSON on standard input', async () => {
  const result = { structuredContent: { issues: ['one'] } }
  fake.answers({ 'call tracker search_issues': { ok: true, result } })
  const call = { connection: 'tracker', name: 'search_issues', input: { query: 'late' } }
  assert.deepEqual(await callTool(fake.guard(), call), result)
  const seen = fake.seen().at(-1)
  assert.deepEqual(seen?.names, ['tracker', 'search_issues'])
  assert.equal(seen.input, '{"query":"late"}')
  assert.equal(fake.seen().filter((one) => one.verb === 'call').length, 1)
})

const kinds: readonly (readonly [string, CatalogCode])[] = [
  ['unreachable', 'connector-unreachable'],
  ['host', 'connector-unreachable'],
  ['refused', 'connector-key-refused'],
  ['malformed', 'connector-answer-malformed'],
  ['too-large', 'connector-answer-malformed'],
  ['something-new', 'connector-answer-malformed'],
  ['version', 'connector-protocol-version'],
  ['timeout', 'connector-timeout'],
  ['redirect', 'connector-redirect'],
  ['drift', 'connector-drifted'],
]

for (const [kind, code] of kinds) {
  void test(`a guard answer of kind ${kind} is the sentence ${code}, naming the connection`, async () => {
    fake.answers({ 'list tracker': failing(kind, 'connection tracker: the limit is 30s') })
    const message = await refuses(listTools(fake.guard(), 'tracker'), code)
    assert.match(message, /^The server of connection tracker /)
    assert.match(message, /the limit is 30s/)
  })
}

void test('a guard that fails, prints no JSON or holds no answer is one sentence', async () => {
  const guard = fake.guard()
  const failed = (script: Readonly<Record<string, unknown>>): Promise<string> => {
    fake.answers(script)
    return refuses(listTools(guard, 'tracker'), 'connector-guard-failed')
  }
  assert.match(await failed({}), /connection tracker: guard mcp: no such answer/)
  assert.match(await failed({ 'list tracker': { exit: 1 } }), /it ended with 1/)
  assert.match(await failed({ 'list tracker': { raw: 'not json' } }), /its answer is not JSON/)
  assert.match(await failed({ 'list tracker': { raw: '"text"' } }), /its answer is not JSON/)
  assert.match(await failed({ 'list tracker': { ok: true } }), /holds no tool list/)
  fake.answers({ 'call tracker t': { ok: true }, 'call tracker u': { ok: false } })
  const call = (name: string) => callTool(guard, { connection: 'tracker', name, input: {} })
  assert.match(await refuses(call('t'), 'connector-guard-failed'), /holds no result/)
  await refuses(call('u'), 'connector-answer-malformed')
  const missing = listTools({ ...guard, binary: join(fake.scratch, 'absent') }, 'tracker')
  assert.match(await refuses(missing, 'connector-guard-failed'), /its binary could not start/)
})

void test('the fake guard answers are replaced whole, never written in place, so a guard starting at that moment reads one whole answer', () => {
  const file = join(fake.scratch, 'mcp.json')
  const before = statSync(file).ino
  fake.answers({ 'list tracker': listed(search) })
  assert.notEqual(statSync(file).ino, before)
  assert.deepEqual(Object.keys(JSON.parse(readFileSync(file, 'utf8')) as object), ['list tracker'])
})
