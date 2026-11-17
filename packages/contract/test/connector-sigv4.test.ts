import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { checkConnector, checkConnections, explain } from '../src/index.js'

type Doc = Record<string, unknown>

const here = dirname(fileURLToPath(import.meta.url))
const objects = (): Doc =>
  JSON.parse(
    readFileSync(join(here, '..', 'examples', 'connectors', 'connector-objects.json'), 'utf8'),
  ) as Doc
const signed = (signIn: Doc): Doc => ({ ...objects(), signIn })

void test('AC-28: a key sign-in may sign with AWS Signature Version 4 for one named service', () => {
  const result = checkConnector(objects())
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  for (const service of ['', 'S3', 's3/x', 'a'.repeat(33)]) {
    assert.equal(checkConnector(signed({ kind: 'key', sigv4: service })).ok, false, service)
  }
})

void test('AC-28: a sigv4 sign-in names no header or prefix and is neither basic nor in the address', () => {
  for (const change of [{ header: 'X-Key' }, { prefix: 'AWS' }, { basic: true }, { path: true }]) {
    const result = checkConnector(signed({ kind: 'key', sigv4: 's3', ...change }))
    assert.equal(result.ok, false, JSON.stringify(change))
  }
})

void test('AC-66: a package may send its bodies as text, and no other encoding than json, form or text', () => {
  assert.equal(checkConnector({ ...objects(), encoding: 'text' }).ok, true)
  assert.equal(checkConnector({ ...objects(), encoding: 'xml' }).ok, false)
})

void test('AC-66: a compiled connection carries its sigv4 service and nothing but a plain name', () => {
  const table = (sigv4: string): Doc => ({
    format: 1,
    connections: {
      objects: {
        driver: 'objects',
        hosts: ['objects.example-storage.com'],
        settings: { site: 'objects.example-storage.com', account: 'reports', region: 'auto' },
        env: [
          { setting: 'key', key: 'OBJECTS_ACCESS_KEY_ID', fallback: false },
          { setting: 'secret', key: 'OBJECTS_SECRET_ACCESS_KEY', fallback: false },
        ],
        signIn: { kind: 'key', sigv4 },
      },
    },
  })
  const result = checkConnections(table('s3'))
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  assert.equal(checkConnections(table('S3 x')).ok, false)
})
