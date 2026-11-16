import assert from 'node:assert/strict'
import { join } from 'node:path'
import { test } from 'node:test'

import { connectorSuite, rules, suiteVersion } from '../src/connector/index.js'
import { brokenBy } from '../src/connector/suite.js'
import { findingsWith, packagesFolder, withTool, type Change } from './connectors/suite-support.js'

connectorSuite(join(packagesFolder, 'sound'))

const NAME = '@baori/connector-sound'

const shapes: readonly (readonly [string, Change, string])[] = [
  ['no package.json', { manifest: () => undefined }, 'its package.json needs a name and a baori'],
  ['no name', { manifest: ({ baori }) => ({ baori }) }, 'its package.json needs a name'],
  ['no block', { manifest: ({ name }) => ({ name }) }, 'needs a name and a baori block'],
  [
    'a name of another driver',
    { manifest: (manifest) => ({ ...manifest, name: '@baori/connector-other' }) },
    'the package name must be @baori/connector-sound or @<scope>/baori-connector-sound',
  ],
  [
    'a later suite version',
    { block: (block) => ({ ...block, suite: 9 }) },
    'it records suite version 9, and this suite is version 4. Update baori.',
  ],
  ['a missing fake', { fake: null }, 'names the file fake.js, which is not in the package.'],
  [
    'a description of another version',
    { spec: (spec) => ({ ...spec, openapi: '2.0' }) },
    'its API description cannot be used. ',
  ],
]

for (const [what, change, sentence] of shapes) {
  void test(`FR-54: ${what} is a wrong shape and nothing else`, async () => {
    const findings = await findingsWith(change)
    assert.deepEqual(
      findings.map(({ rule, tool }) => [rule, tool]),
      [[rules.shape, undefined]],
    )
    assert.equal(findings[0]?.sentence.includes(sentence), true, findings[0]?.sentence)
  })
}

void test('FR-54: a tool that names an operation the description does not hold is a wrong shape naming the tool', async () => {
  const findings = await findingsWith({ block: withTool('get-note', { operation: 'gone' }) })
  assert.deepEqual(
    findings.map(({ sentence }) => sentence),
    [
      `${NAME}, tool get-note: wrong shape: it names the operation gone, which the API ` +
        'description does not hold.',
    ],
  )
})

void test('AC-48: a tool that requires an input field its operation does not take is a wrong shape naming the field', async () => {
  const findings = await findingsWith({ block: withTool('get-note', { required: ['gone'] }) })
  assert.deepEqual(
    findings.map(({ rule, tool }) => [rule, tool]),
    [[rules.shape, 'get-note']],
  )
  assert.match(
    findings[0]?.sentence ?? '',
    /it requires the input field gone, which its operation/u,
  )
})

void test('FR-54: the sentences of one rule are the ones a failed check shows', () => {
  const findings = [
    { rule: rules.host, sentence: 'a' },
    { rule: rules.fake, tool: 't', sentence: 'b' },
  ]
  assert.deepEqual(brokenBy(findings, rules.fake), ['b'])
  assert.deepEqual(brokenBy(findings, rules.secret), [])
})

void test('FR-52: the suite has a version, and a read may sit on a HEAD', async () => {
  assert.equal(suiteVersion, 4)
  const spec = (document: Record<string, unknown>): Record<string, unknown> => {
    const paths = document.paths as Record<string, Record<string, unknown>>
    const note = paths['/notes/{id}'] ?? {}
    return { ...document, paths: { ...paths, '/notes/{id}': { head: note.get } } }
  }
  assert.deepEqual(await findingsWith({ spec }), [])
})

void test('AC-43: an undeclared host and an unmarked write are both named when a package has both', async () => {
  const findings = await findingsWith({
    block: (block) =>
      withTool('create-note', { access: 'read' })({ ...block, hosts: ['other.example'] }),
  })
  assert.deepEqual(
    findings.map(({ rule }) => rule),
    [rules.host, rules.write],
  )
})

void test('AC-42: an approval channel without chat:write among its scopes fails, naming the scope', async () => {
  const findings = await findingsWith({
    block: (block) => ({
      ...block,
      approvals: { channel: 'chat', scopes: ['chat:write'] },
      scopes: [],
    }),
  })
  const sentences = brokenBy(findings, rules.approvals).join('\n')
  assert.match(sentences, /needs the scope chat:write, which its scopes do not list/u)
  const unsigned = await findingsWith({
    block: (block) => ({
      ...block,
      webhook: undefined,
      approvals: { channel: 'chat', scopes: ['chat:write'] },
      scopes: ['chat:write'],
    }),
  })
  assert.match(brokenBy(unsigned, rules.approvals).join('\n'), /no webhook block/u)
})

void test('AC-35: a package declaring an approval channel with signing and its scopes passes', async () => {
  const findings = await findingsWith({
    block: (block) => ({
      ...block,
      approvals: { channel: 'chat', scopes: ['chat:write'] },
      scopes: ['chat:write'],
      webhook: { signing: 'slack', secret: 'CHAT_SIGNING_SECRET' },
    }),
  })
  assert.deepEqual(brokenBy(findings, rules.approvals), [])
})

void test('AC-41: a POST marked query: true is a read, and one not marked is an unmarked write', async () => {
  const query = await findingsWith({
    block: withTool('create-note', { access: 'read', query: true }),
  })
  assert.deepEqual(brokenBy(query, rules.write), [])
  const plain = await findingsWith({ block: withTool('create-note', { access: 'read' }) })
  assert.match(brokenBy(plain, rules.write).join('\n'), /or a POST marked query: true/u)
})
