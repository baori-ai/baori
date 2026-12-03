import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { contractSchemas, fixtureVerdict, readerSchemas } from '../src/index.js'
import { newAjv } from '../src/validate.js'

type Node = Record<string, unknown>
type Name = 'payloadType' | 'signatureRefusal' | 'signatureScheme'

const readerSources = [
  'common.json',
  'release.json',
  'trust-policy.json',
  'state.json',
  'case.json',
  'receipt.json',
  'source-upload.json',
  'code-settings.json',
  'config-version.json',
  'protocol/desired-state.json',
  'protocol/sync-reply.json',
  'protocol/observed-state.json',
  'protocol/sync-call.json',
]
const script = new URL('../scripts/generate-readers.ts', import.meta.url).pathname

/** Runs the generator over one schema of a test's own, the way the build runs it over the seven. */
function makeReader(schema: Node): Node {
  const dir = mkdtempSync(join(tmpdir(), 'reader-'))
  try {
    writeFileSync(join(dir, 'in.json'), JSON.stringify(schema))
    const args = ['--import', 'tsx', script, '--in', join(dir, 'in.json')]
    execFileSync(process.execPath, [...args, '--out', join(dir, 'out.json')], { stdio: 'ignore' })
    return JSON.parse(readFileSync(join(dir, 'out.json'), 'utf8')) as Node
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
}

/** Runs the build step: the generator over the seven schemas, writing reader/. */
function buildReaders(): Record<string, string> {
  execFileSync(process.execPath, ['--import', 'tsx', script], { stdio: 'ignore' })
  return Object.fromEntries(readerSources.map((file) => [file, read(`reader/${file}`)]))
}

const read = (path: string): string => readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')

const writer: Node = {
  $id: 'https://baori.ai/schema/probe/v1.json',
  type: 'object',
  required: ['kind', 'digest'],
  additionalProperties: false,
  properties: {
    kind: { type: 'string', enum: ['a', 'b'], 'x-open': true },
    fixed: { type: 'string', enum: ['x', 'y'], 'x-open': false },
    digest: { $ref: 'https://baori.ai/schema/common/v1.json#/$defs/digest' },
    nested: {
      type: 'object',
      additionalProperties: false,
      properties: { enum: { type: 'string' } },
    },
  },
}

// @obligation AC-10
void test('AC-10: writers closed, readers open', () => {
  const probe = { kind: 'c', digest: `sha256:${'a'.repeat(64)}`, extra: 1 }
  const writerAjv = newAjv()
  writerAjv.addSchema(contractSchemas.common)
  const readerAjv = newAjv()
  readerAjv.addSchema(readerSchemas.common)
  const strict = writerAjv.compile(writer)
  const tolerant = readerAjv.compile(makeReader(writer))
  assert.equal(strict(probe), false, 'the writer refuses an unknown field and value')
  assert.equal(tolerant(probe), true, 'the reader accepts both')
  const later = { kind: 'a', digest: `sha512:${'b'.repeat(128)}` }
  assert.equal(tolerant(later), true, 'the reader accepts a later digest algorithm')
  assert.equal(strict(later), false, 'the writer writes sha256 only')
  assert.equal(tolerant({ extra: 1 }), false, 'required is kept')
})

// @obligation AC-10
void test('AC-10: a fixture the writer refuses is read by the reader', () => {
  const unknownField = JSON.parse(
    read('conformance/release/fail/unknown-field-reader-accepts.json'),
  ) as unknown
  assert.equal(fixtureVerdict('release', unknownField, 'writer'), false)
  assert.equal(fixtureVerdict('release', unknownField, 'reader'), true)
  const unknownVerdict = JSON.parse(
    read('conformance/release/fail/unknown-verdict-reader-accepts.json'),
  ) as unknown
  assert.equal(fixtureVerdict('release', unknownVerdict, 'writer'), false)
  assert.equal(fixtureVerdict('release', unknownVerdict, 'reader'), true)
})

// @obligation AC-11
void test('AC-11: the reader generator is mechanical and stable', () => {
  const reader = makeReader(writer)
  assert.equal(reader.additionalProperties, undefined, 'the object opens')
  assert.deepEqual(reader.required, ['kind', 'digest'], 'required is kept')
  assert.equal(reader.$id, 'https://baori.ai/schema/reader/probe/v1.json')
  const properties = reader.properties as Record<'kind' | 'fixed' | 'digest' | 'nested', Node>
  assert.deepEqual(properties.kind, { type: 'string', 'x-known-values': ['a', 'b'] })
  assert.deepEqual(properties.fixed, { type: 'string', enum: ['x', 'y'] }, 'a closed enum stays')
  assert.equal(
    properties.digest.$ref,
    'https://baori.ai/schema/reader/common/v1.json#/$defs/digest',
  )
  const nested = properties.nested
  assert.equal(nested.additionalProperties, undefined)
  assert.deepEqual(nested.properties, { enum: { type: 'string' } }, 'a property named enum')
  assert.deepEqual(makeReader(writer), reader, 'the same input gives the same output')
  assert.equal(writer.additionalProperties, false, 'the writer schema is not changed')

  const digest = (readerSchemas.common.$defs as Record<'digest', Node>).digest
  assert.equal(digest.pattern, '^[a-z0-9]+:[0-9a-f]{64,128}$')
  assert.equal(digest['x-reader-pattern'], undefined)
})

// @obligation AC-11
void test('AC-11: two runs over the whole contract give byte-identical output', () => {
  const first = buildReaders()
  assert.deepEqual(buildReaders(), first)
  const common = readerSchemas.common.$defs as Record<Name, Node>
  for (const name of ['payloadType', 'signatureRefusal', 'signatureScheme'] as const) {
    const def = common[name]
    assert.equal(def.type, 'string', name)
    assert.equal(def.enum, undefined, `${name} is no closed enum in the reader`)
    assert.ok(Array.isArray(def['x-known-values']), `${name} lists its known values`)
  }
})

// @obligation AC-12
void test('AC-12: generated outputs are fresh', () => {
  const committed = Object.fromEntries(readerSources.map((f) => [f, read(`reader/${f}`)]))
  assert.deepEqual(buildReaders(), committed, 'reader/ is stale; run npm run generate:readers')
  const before = read('src/types.ts')
  const types = new URL('../scripts/generate-types.ts', import.meta.url).pathname
  execFileSync(process.execPath, ['--import', 'tsx', types], { stdio: 'ignore' })
  assert.equal(read('src/types.ts'), before, 'src/types.ts is stale; run npm run generate')
})
