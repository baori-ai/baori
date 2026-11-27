import assert from 'node:assert/strict'
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkStore } from '@baori/contract'

import { ensureIgnored } from '../src/cli/build/gitignore.js'
import { writeConfigFiles } from '../src/cli/build/config-files.js'
import { runConfig } from '../src/compile/config/run-config.js'
import { defineStore, takeStore } from '../src/store/define-store.js'
import { refuses } from './__fixtures__/compile.js'
import { connectionsFile, within } from './config-support.js'

const connections = connectionsFile(
  "{\n  'orders-db': { driver: 'postgres', url: env('ORDERS_DB_URL') },\n" +
    "  shop: { driver: 'http', hosts: ['shop.example'] },\n}",
)

const storeFile = (body: string): string =>
  `import { defineStore } from 'BAORI'\n\nexport const s = defineStore(${body})\n`

const project = (body: string): Record<string, string> => ({
  'config/connections.ts': connections,
  'config/store.ts': storeFile(body),
})

void test('AC-23: config/store.ts naming a postgres connection compiles to .baori/store.json', () =>
  within(project("{ connection: 'orders-db' }"), async (root) => {
    const compiled = await runConfig(root)
    assert.deepEqual(compiled.compiledStore, { store: 1, connection: 'orders-db' })
    assert.equal(checkStore(compiled.compiledStore).ok, true)
    assert.deepEqual(compiled.connections.connections['orders-db']?.env, [
      { setting: 'url', key: 'ORDERS_DB_URL', fallback: false },
    ])
    writeConfigFiles(root, compiled)
    assert.deepEqual(JSON.parse(readFileSync(join(root, '.baori/store.json'), 'utf8')), {
      store: 1,
      connection: 'orders-db',
    })
    writeConfigFiles(root, { connections: compiled.connections, keys: compiled.keys })
    assert.throws(() => readFileSync(join(root, '.baori/store.json')), /ENOENT/)
  }))

const refusedCases: readonly (readonly [string, string, RegExp])[] = [
  ['a missing connection', "{ connection: 'nowhere' }", /does not declare/],
  ['a connection that is not postgres', "{ connection: 'shop' }", /driver is http, not postgres/],
  ['any other field', "{ connection: 'orders-db', url: 'postgres://x' }", /holds url/],
  ['no connection at all', '{}', /names no connection/],
  ['something that is not an object', "'orders-db'", /not an object/],
]

for (const [name, body, sentence] of refusedCases) {
  void test(`AC-23: the build refuses config/store.ts with ${name}, in a sentence`, () =>
    within(project(body), async (root) => {
      const message = await refuses(runConfig(root), 'store-bad-entry')
      assert.match(message, sentence)
      assert.match(message, /config\/store\.ts/)
    }))
}

void test('AC-23: a postgres url given as a plain value is refused, so it is read through env() only', () =>
  within(
    {
      'config/connections.ts': connectionsFile(
        "{ db: { driver: 'postgres', url: 'postgres://x' } }",
      ),
    },
    async (root) => {
      await assert.rejects(runConfig(root), /env\(/)
    },
  ))

void test('AC-23: defineStore outside config/store.ts is refused', () => {
  defineStore({ connection: 'orders-db' })
  assert.throws(() => takeStore('config/models.ts'), /config\/store\.ts only/)
  assert.equal(takeStore('config/store.ts'), undefined)
})

void test('AC-26: the build adds storage/ to .gitignore once and keeps a line already there', () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-store-'))
  try {
    writeFileSync(join(root, '.gitignore'), 'node_modules/')
    ensureIgnored(root)
    ensureIgnored(root)
    assert.equal(
      readFileSync(join(root, '.gitignore'), 'utf8'),
      'node_modules/\n.baori/*\n!.baori/pinned/\n!.baori/frozen.json\n!.baori/attacks-seen.json\n!.baori/last-release.json\n!.baori/set-aside\n!.baori/config/\n!.baori/erased.json\nstorage/\n',
    )
    writeFileSync(join(root, '.gitignore'), '.baori/\n/storage\n')
    ensureIgnored(root)
    assert.equal(readFileSync(join(root, '.gitignore'), 'utf8'), '.baori/\n/storage\n')
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})
