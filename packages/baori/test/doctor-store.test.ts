import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { doctorCommand } from '../src/cli/doctor/doctor-command.js'
import { guardStore, storeArgs, storeRow, type StoreLine } from '../src/cli/doctor/doctor-store.js'
import { doctorLines } from '../src/cli/doctor/doctor-table.js'
import { guardArgs } from '../src/cli/dev/guard-args.js'
import { guardFiles } from '../src/cli/build/plans-folder.js'

const healthy: StoreLine = {
  kind: 'embedded',
  at: 'storage/baori.db',
  version: 2,
  current: 2,
  ok: true,
}

void test('AC-15: doctor shows the store like a connection: a dot, where it is and its schema version', () => {
  assert.deepEqual(storeRow(healthy), [
    'Store:',
    '● green  storage/baori.db (embedded, schema 2 of 2)',
  ])
  const ahead = {
    ...healthy,
    version: 3,
    ok: false,
    reason: 'the store was written by a newer guard',
  }
  assert.deepEqual(storeRow(ahead), [
    'Store:',
    '○ red  storage/baori.db (embedded, schema 3 of 2): the store was written by a newer guard',
  ])
  assert.deepEqual(
    doctorLines({ doctor: 1, mode: 'live', ready: false, connections: [], store: ahead }),
    ['No connections are declared in config/.', ...storeRow(ahead)],
  )
  const postgres = { ...healthy, kind: 'postgres', at: 'orders-db' }
  assert.match(storeRow(postgres)[1] ?? '', /orders-db \(postgres, schema 2 of 2\)/)
})

void test('AC-15: baori dev passes the store file and the store choice to the guard', () => {
  const files = guardFiles('/p')
  const args = guardArgs(
    {
      ...files,
      binary: 'g',
      port: 1,
      plans: '/p/.baori/plans',
      worker: 'w',
      onLog: () => undefined,
    },
    [],
  )
  assert.deepEqual(args.slice(args.indexOf('--store'), args.indexOf('--store') + 4), [
    '--store',
    '/p/storage/baori.db',
    '--store-config',
    '/p/.baori/store.json',
  ])
  assert.deepEqual(storeArgs('/p').slice(0, 3), ['store', '--store', '/p/storage/baori.db'])
})

void test('AC-15: doctor reads the store from guard store and goes red when the store is not ready', async () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-doctor-store-'))
  try {
    writeFileSync(join(root, 'package.json'), '{}')
    const line = await guardStore(root)
    assert.ok(line)
    assert.equal(line.kind, 'embedded')
    assert.equal(line.ok, true)
    mkdirSync(join(root, '.baori/plans'), { recursive: true })
    writeFileSync(join(root, '.baori/connections.json'), '{"format":1,"connections":{}}')
    const said: string[] = []
    const io = { cwd: root, out: (text: string) => said.push(text), err: () => undefined }
    const readStore = async (): Promise<StoreLine> =>
      Promise.resolve({ ...healthy, ok: false, reason: 'not writable' })
    assert.equal(await doctorCommand({ json: false, fakes: false, readStore }, io as never, {}), 1)
    assert.match(said.join('\n'), /○ red {2}storage\/baori\.db .*: not writable/)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

void test('AC-7: with BAORI_STORE=memory baori dev keeps the in-memory store, so test runs write no store file', () => {
  const before = process.env.BAORI_STORE
  process.env.BAORI_STORE = 'memory'
  try {
    assert.equal(guardFiles('/p').store, 'memory')
  } finally {
    if (before === undefined) delete process.env.BAORI_STORE
    else process.env.BAORI_STORE = before
  }
})
