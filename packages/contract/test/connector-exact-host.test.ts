import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { checkConnector, checkConnections, explain } from '../src/index.js'

type Doc = Record<string, unknown>

const here = dirname(fileURLToPath(import.meta.url))
const site = (): Doc =>
  JSON.parse(
    readFileSync(join(here, '..', 'examples', 'connectors', 'connector-site.json'), 'utf8'),
  ) as Doc
const keyed = (signIn: Doc): Doc => ({ ...site(), siteHost: '.', signIn })

void test('AC-27: a lone dot siteHost lets each connection name its whole host, and other bare endings are refused', () => {
  const result = checkConnector(keyed({ kind: 'key', basic: true }))
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  for (const ending of ['', '..', 'example.com', '.-x', '.A']) {
    assert.equal(checkConnector({ ...site(), siteHost: ending }).ok, false, ending)
  }
})

void test('AC-24: a basic key sign-in names no header and no prefix, and basic is a yes or no', () => {
  assert.equal(checkConnector(keyed({ kind: 'key', basic: false, header: 'X-Key' })).ok, true)
  for (const change of [{ header: 'X-Key' }, { prefix: 'Basic' }, { basic: 'yes' }]) {
    const result = checkConnector(keyed({ kind: 'key', basic: true, ...change }))
    assert.equal(result.ok, false, JSON.stringify(change))
  }
})

void test('AC-24: a compiled connection carries a basic key sign-in', () => {
  const connection = {
    driver: 'woocommerce',
    settings: { site: 'shop.example.com' },
    env: [],
    signIn: { kind: 'key', basic: true },
  }
  const result = checkConnections({ format: 1, connections: { store: connection } })
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  const wrong = { ...connection, signIn: { kind: 'key', basic: 'yes' } }
  assert.equal(checkConnections({ format: 1, connections: { store: wrong } }).ok, false)
})
