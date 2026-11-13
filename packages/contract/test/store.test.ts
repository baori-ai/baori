import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { checkStore, explain, schemaIds, schemas, storeFormat } from '../src/index.js'

const here = dirname(fileURLToPath(import.meta.url))
const example = (): Record<string, unknown> =>
  JSON.parse(readFileSync(join(here, '..', 'examples', 'store', 'store.json'), 'utf8')) as Record<
    string,
    unknown
  >

void test('AC-23: the example store choice names one connection at the current format', () => {
  const result = checkStore(example())
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  assert.equal(example().store, storeFormat)
  assert.equal(schemaIds.store, (schemas.store as { $id: string }).$id)
})

void test('AC-23: a store choice holding anything but its connection is refused', () => {
  assert.equal(checkStore({ ...example(), url: 'postgres://x' }).ok, false)
  assert.equal(checkStore({ ...example(), store: 2 }).ok, false)
  assert.equal(checkStore({ store: 1 }).ok, false)
  assert.equal(checkStore({ store: 1, connection: 'Orders DB' }).ok, false)
})
