import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkVerified, explain, schemaIds, schemas, verifiedFormat } from '../src/index.js'

const hash = `sha256:${'a'.repeat(64)}`
const integrity = `sha512-${'A'.repeat(86)}==`

const entry = (more: Record<string, unknown> = {}): Record<string, unknown> => ({
  name: '@acme/baori-connector-notes',
  version: '1.2.0',
  source: { kind: 'npm', integrity },
  content: hash,
  suite: 4,
  result: 'pass',
  hosts: ['api.notes.example'],
  scopes: ['notes:read', 'notes:write'],
  tools: {
    'get-note': { access: 'read', scopes: ['notes:read'] },
    'add-note': { access: 'write', scopes: ['notes:write'] },
  },
  ...more,
})

const file = (...packages: unknown[]): unknown => ({ format: verifiedFormat, packages })

void test('AC-4: an entry holds name, version, source, integrity, content hash, suite version, hosts, scopes and each tool', () => {
  const checked = checkVerified(file(entry()))
  assert.equal(checked.ok, true, checked.ok ? '' : explain(checked.problems))
  assert.equal(schemaIds.verified, 'https://baori.ai/schema/verified.json')
  assert.equal(schemas.verified.$id, schemaIds.verified)
})

void test('AC-12: a first-party entry names the repository as its source and needs no integrity', () => {
  const ours = entry({ name: '@baori/connector-slack', source: { kind: 'repository' } })
  assert.equal(checkVerified(file(ours)).ok, true)
  const mixed = entry({ source: { kind: 'repository', integrity } })
  assert.equal(checkVerified(file(mixed)).ok, false)
})

void test('AC-6: an entry with an edited result, no integrity, a bad hash or a name outside the naming rules is refused', () => {
  for (const bad of [
    entry({ result: 'fail' }),
    entry({ source: { kind: 'npm' } }),
    entry({ content: 'sha256:short' }),
    entry({ name: 'notes-connector' }),
    entry({ version: 'latest' }),
    entry({ tools: { 'get-note': { access: 'maybe', scopes: [] } } }),
  ]) {
    assert.equal(checkVerified(file(bad)).ok, false, JSON.stringify(bad))
  }
})

void test('AC-64: an MCP-backed entry records the server version and every tool hash from its pin', () => {
  const backed = entry({ mcp: { protocol: '2025-06-18', tools: { 'get-note': hash } } })
  assert.equal(checkVerified(file(backed)).ok, true)
  const unhashed = entry({ mcp: { protocol: '2025-06-18', tools: { 'get-note': 'x' } } })
  assert.equal(checkVerified(file(unhashed)).ok, false)
})

void test('AC-12: the example listing holds a repository and an npm entry and passes checkVerified', () => {
  const example = JSON.parse(
    readFileSync(join(import.meta.dirname, '../examples/connectors/verified.json'), 'utf8'),
  ) as { packages: { source: { kind: string } }[] }
  assert.equal(checkVerified(example).ok, true)
  assert.deepEqual(
    example.packages.map(({ source }) => source.kind),
    ['npm', 'repository'],
  )
})
