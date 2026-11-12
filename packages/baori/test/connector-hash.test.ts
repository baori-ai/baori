import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { test } from 'node:test'

import { canonicalJson, digestOf, toolHash } from '../src/connectors/tool-hash.js'
import { grantName, toolNameOf, toolNames } from '../src/connectors/tool-name.js'
import { visible } from '../src/errors/connectors/names.js'
import { refuses } from './__fixtures__/compile.js'

interface Pinned {
  readonly tools: readonly { name: string; description: string; input: object; hash: string }[]
}

const example = (name: string): unknown =>
  JSON.parse(
    readFileSync(
      createRequire(import.meta.url).resolve(`@baori/contract/examples/connectors/${name}`),
      'utf8',
    ),
  )

const refused = (
  run: () => unknown,
  code: 'connector-bad-tool-name' | 'connector-tool-name-clash',
) => refuses(Promise.resolve().then(run), code)

void test('the hash of each tool in the contract pinned example is recomputed here', () => {
  for (const tool of (example('pinned.json') as Pinned).tools) {
    assert.equal(toolHash(tool), tool.hash, tool.name)
  }
})

void test('the digest of the recorded example input is recomputed here', () => {
  const { calls } = example('recorded.json') as { calls: { input: unknown; digest: string }[] }
  assert.equal(digestOf(calls[0]?.input), calls[0]?.digest)
})

void test('AC-3: reordered schema keys give the same hash and the same canonical bytes', () => {
  const tool = { name: 'search', description: 'Finds.', input: { type: 'object', required: ['q'] } }
  const reordered = {
    input: { required: ['q'], type: 'object' },
    description: 'Finds.',
    name: 'search',
  }
  assert.equal(toolHash(tool), toolHash(reordered))
  assert.equal(
    canonicalJson({ b: 1, a: [{ d: null, c: 'x' }] }),
    '{"a":[{"c":"x","d":null}],"b":1}',
  )
})

void test('AC-2: a change to only the name, the description or one schema changes the hash', () => {
  const tool = { name: 'search', description: 'Finds.', input: { type: 'object' }, output: {} }
  const changes = [
    { ...tool, name: 'find' },
    { ...tool, description: 'Finds everything.' },
    { ...tool, input: { type: 'string' } },
    { ...tool, output: { type: 'object' } },
    { name: tool.name, description: tool.description, input: tool.input },
  ]
  for (const change of changes) {
    assert.notEqual(toolHash(change), toolHash(tool), JSON.stringify(change))
  }
})

void test('the canonical form writes the escapes the guard writes', () => {
  assert.equal(
    canonicalJson(`<a & b>${String.fromCharCode(0x2028)}`),
    '"\\u003ca \\u0026 b\\u003e\\u2028"',
  )
})

void test('a server name becomes a kebab-case tool name under its connection', () => {
  const names = ['search_issues', 'createIssue', 'Get-Ticket', 'list__all_', 'HTTPGet2']
  const tools = ['search-issues', 'create-issue', 'get-ticket', 'list-all', 'httpget2']
  assert.deepEqual([...toolNames('tracker', names).values()], tools)
  assert.equal(grantName('tracker', 'search-issues'), 'tracker/search-issues')
})

void test('AC-13: a name with a slash, a dot segment, a quote, a newline or a control character stops the build', async () => {
  for (const name of ['a/b', '..', 'a.b', 'a"b', "a'b", 'a\nb', 'a\u0007b', '', 7, undefined]) {
    const message = await refused(() => toolNameOf('tracker', name), 'connector-bad-tool-name')
    assert.equal(message.includes('\n') || message.includes(String.fromCharCode(7)), false)
    assert.match(message, /^The server of connection tracker lists a tool named "/u)
  }
})

void test('a name at 64 characters passes and one over it is refused', async () => {
  assert.equal(toolNameOf('tracker', 'a'.repeat(64)), 'a'.repeat(64))
  await refused(() => toolNameOf('tracker', 'a'.repeat(65)), 'connector-bad-tool-name')
})

void test('a name with no letter to start on is refused', async () => {
  for (const name of ['123', '_', '-', '9lives']) {
    await refused(() => toolNameOf('tracker', name), 'connector-bad-tool-name')
  }
})

void test('two names of one server that become the same tool stop the build naming both', async () => {
  const message = await refused(
    () => toolNames('tracker', ['create_issue', 'createIssue']),
    'connector-tool-name-clash',
  )
  assert.match(message, /lists the tools create_issue and createIssue/u)
  assert.match(message, /granted as tracker\/create-issue/u)
})

void test('AC-17: server text is shown with escape characters written out and cut short', () => {
  assert.equal(visible('\u001b[2Jhi\u009b'), '"\\u001b[2Jhi\\u009b"')
  assert.equal(visible('x'.repeat(200)).length, 82)
  assert.equal(visible(7), '"7"')
})
