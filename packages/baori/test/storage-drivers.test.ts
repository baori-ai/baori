import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { checkStorageDrivers, storageDrivers } from '../src/store/storage-drivers.js'

const repo = join(dirname(fileURLToPath(import.meta.url)), '..', '..', '..')

const withPackages = (names: readonly string[], body: (root: string) => void): void => {
  const root = mkdtempSync(join(tmpdir(), 'baori-storage-'))
  try {
    const dependencies = Object.fromEntries(names.map((name) => [name, '*']))
    writeFileSync(join(root, 'package.json'), JSON.stringify({ name: 'shop', dependencies }))
    for (const name of names) {
      const folder = join(root, 'node_modules', name)
      mkdirSync(folder, { recursive: true })
      const from = join(repo, 'packages', name.replace('@baori/', ''), 'package.json')
      writeFileSync(join(folder, 'package.json'), readFileSync(from, 'utf8'))
    }
    body(root)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
}

void test('AC-50: the build reads the installed memory and knowledge drivers as data', () => {
  withPackages(
    ['@baori/memory-postgres', '@baori/knowledge-postgres', '@baori/model-local'],
    (root) => {
      const found = storageDrivers(root)
      assert.deepEqual(
        found.map((one) => [one.package, one.kind, one.driver, one.abilities.meaning]),
        [
          ['@baori/knowledge-postgres', 'knowledge', 'postgres', true],
          ['@baori/memory-postgres', 'memory', 'postgres', false],
        ],
      )
    },
  )
})

void test('AC-50: a Postgres driver with no postgres connection in config/store.ts is refused with a sentence', () => {
  withPackages(['@baori/memory-postgres'], (root) => {
    const drivers = storageDrivers(root)
    assert.throws(
      () => {
        checkStorageDrivers(drivers, undefined)
      },
      (error: Error & { code?: string }) =>
        error.code === 'store-driver-without-store' &&
        error.message.includes('@baori/memory-postgres') &&
        error.message.includes('config/store.ts'),
    )
    assert.doesNotThrow(() => {
      checkStorageDrivers(drivers, { store: 1, connection: 'orders-db' })
    })
    assert.doesNotThrow(() => {
      checkStorageDrivers([], undefined)
    })
  })
})

void test('AC-50: the guard module gains no dependency for the Postgres drivers', () => {
  const goMod = readFileSync(join(repo, 'runtime', 'go.mod'), 'utf8')
  const required = [...goMod.matchAll(/^\s+([\w./-]+) v[\d.]+(?! \/\/ indirect)$/gm)].map(
    (m) => m[1],
  )
  assert.deepEqual(
    [...required].sort(),
    [
      'github.com/go-sql-driver/mysql',
      'github.com/jackc/pgx/v5',
      'github.com/santhosh-tekuri/jsonschema/v6',
      'github.com/sigstore/sigstore-go',
      'modernc.org/sqlite',
    ].sort(),
  )
})
