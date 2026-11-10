import { test } from 'node:test'
import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { checkRecorded, explain, recordedFormat, schemaIds, schemas } from '../src/index.js'

type Doc = Record<string, unknown>

interface Example {
  format: number
  calls: Doc[]
}

const here = dirname(fileURLToPath(import.meta.url))
const read = (name: string): unknown =>
  JSON.parse(readFileSync(join(here, '..', 'examples', 'connectors', name), 'utf8'))
const recorded = (): Example => read('recorded.json') as Example

const withCall = (change: Doc): Doc => ({
  ...recorded(),
  calls: [{ ...recorded().calls[0], ...change }],
})

void test('AC-56: the example recorded answers pass checkRecorded at the current format', () => {
  const result = checkRecorded(recorded())
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  assert.equal(recorded().format, recordedFormat)
  assert.equal(schemaIds.recorded, (schemas.recorded as { $id: string }).$id)
})

void test('AC-56: the example call carries the digest of its input and the hash of its pinned tool', () => {
  const call = recorded().calls[0] ?? {}
  const digest = createHash('sha256').update(JSON.stringify(call.input)).digest('hex')
  assert.equal(call.digest, `sha256:${digest}`)
  const pinned = read('pinned.json') as { tools: Doc[] }
  assert.equal(call.hash, pinned.tools.find((tool) => tool.tool === call.tool)?.hash)
})

void test('AC-56: recorded answers of another format or with an unknown field are refused', () => {
  assert.equal(checkRecorded({ ...recorded(), format: 2 }).ok, false)
  assert.equal(checkRecorded({ ...recorded(), token: 'fake-key' }).ok, false)
})

void test('AC-56: a recorded call has no place for request headers', () => {
  assert.equal(checkRecorded(withCall({ headers: { authorization: 'fake-key' } })).ok, false)
})

void test('AC-56: a recorded call with no digest, no hash or a tool that is not kebab case is refused', () => {
  assert.equal(checkRecorded(withCall({ digest: undefined })).ok, false)
  assert.equal(checkRecorded(withCall({ hash: undefined })).ok, false)
  assert.equal(checkRecorded(withCall({ tool: '../keys' })).ok, false)
})

void test('AC-56: an answer may be any JSON value', () => {
  for (const answer of ['text', 7, null, [1], { ok: true }]) {
    assert.ok(checkRecorded(withCall({ answer })).ok, JSON.stringify(answer))
  }
})
