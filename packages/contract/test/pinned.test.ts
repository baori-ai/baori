import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { checkPinned, explain, pinnedFormat, schemaIds, schemas } from '../src/index.js'

type Doc = Record<string, unknown>

interface Example {
  format: number
  tools: Doc[]
}

const here = dirname(fileURLToPath(import.meta.url))
const pinned = (): Example =>
  JSON.parse(
    readFileSync(join(here, '..', 'examples', 'connectors', 'pinned.json'), 'utf8'),
  ) as Example

const canonical = (value: unknown): string => {
  if (Array.isArray(value)) return `[${value.map(canonical).join(',')}]`
  if (value === null || typeof value !== 'object') return JSON.stringify(value)
  const doc = value as Doc
  const fields = Object.keys(doc)
    .sort()
    .map((key) => `${JSON.stringify(key)}:${canonical(doc[key])}`)
  return `{${fields.join(',')}}`
}

const hashOf = ({ name, description, input, output }: Doc): string => {
  const hashed =
    output === undefined ? { name, description, input } : { name, description, input, output }
  return `sha256:${createHash('sha256').update(canonical(hashed)).digest('hex')}`
}

const withFirst = (change: Doc): Doc => {
  const [first, ...rest] = pinned().tools
  return { ...pinned(), tools: [{ ...first, ...change }, ...rest] }
}

void test('AC-56: the example pinned file passes checkPinned at the current format', () => {
  const result = checkPinned(pinned())
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  assert.equal(pinned().format, pinnedFormat)
  assert.equal(schemaIds.pinned, (schemas.pinned as { $id: string }).$id)
})

void test('AC-56: each example hash is the sha256 of the canonical name, description and schemas', () => {
  for (const tool of pinned().tools) assert.equal(tool.hash, hashOf(tool), String(tool.name))
})

void test('AC-56: a pinned file of another format, with no protocol or with an unknown field is refused', () => {
  assert.equal(checkPinned({ ...pinned(), format: 2 }).ok, false)
  assert.equal(checkPinned({ ...pinned(), protocol: undefined }).ok, false)
  assert.equal(checkPinned({ ...pinned(), token: 'fake-key' }).ok, false)
  assert.equal(checkPinned(withFirst({ headers: { authorization: 'fake-key' } })).ok, false)
})

void test('AC-56: a server name with a slash, a dot, a quote or a newline has no place in a pin', () => {
  for (const name of ['a/b', '..', 'a"b', 'a\nb', '', 'a'.repeat(65)]) {
    assert.equal(checkPinned(withFirst({ name })).ok, false, JSON.stringify(name))
  }
  assert.ok(checkPinned(withFirst({ name: 'a'.repeat(64) })).ok)
})

void test('AC-56: a tool name that is not kebab case or a hash of another shape is refused', () => {
  assert.equal(checkPinned(withFirst({ tool: 'create_issue' })).ok, false)
  assert.equal(checkPinned(withFirst({ hash: 'md5:abc' })).ok, false)
})
