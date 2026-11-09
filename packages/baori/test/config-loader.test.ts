import assert from 'node:assert/strict'
import { test } from 'node:test'

import { emptyConfig, runConfig } from '../src/compile/config/run-config.js'
import { rootOf } from './__fixtures__/compile.js'
import { connectionsFile, within } from './config-support.js'

void test('AC-20: config/connections/ merges to the same output as the one file', async () => {
  const one = await runConfig(rootOf('config-shop'))
  const split = await runConfig(rootOf('config-split'))
  assert.equal(JSON.stringify(split), JSON.stringify(one))
})

void test('a connection compiles to its driver, plain settings, key names and normalised hosts', async () => {
  const { connections } = await runConfig(rootOf('config-shop'))
  assert.deepEqual(connections.connections.carrier, {
    driver: 'http',
    settings: { headers: { region: 'eu' } },
    env: [
      { setting: 'headers.auth', key: 'CARRIER_AUTH', fallback: false },
      { setting: 'token', key: 'CARRIER_TOKEN', fallback: true },
    ],
    hosts: ['api.carrier.example'],
  })
  assert.deepEqual(Object.keys(connections.connections), ['carrier', 'payments', 'shop'])
})

void test('every env key of config/ is listed once with its connections or its file', async () => {
  const { keys } = await runConfig(rootOf('config-shop'))
  assert.deepEqual(keys, [
    { key: 'APP_REGION', owners: ['config/app.ts'] },
    { key: 'CARRIER_AUTH', owners: ['carrier', 'config/app.ts'] },
    { key: 'CARRIER_TOKEN', owners: ['carrier'] },
  ])
})

void test('a project with no config/ compiles to no connection and no key', async () => {
  assert.deepEqual(await runConfig(rootOf('bare')), emptyConfig)
})

void test('connections declared in another key order compile to the same bytes (NFR-1)', async () => {
  const forward = `{ a: { driver: 'http', hosts: ['b.example', 'a.example'], token: env('A_KEY') }, b: { driver: 'fakes' } }`
  const backward = `{ b: { driver: 'fakes' }, a: { token: env('A_KEY'), hosts: ['a.example', 'b.example'], driver: 'http' } }`
  const first = await within({ 'config/connections.ts': connectionsFile(forward) }, runConfig)
  const second = await within({ 'config/connections.ts': connectionsFile(backward) }, runConfig)
  assert.equal(JSON.stringify(second), JSON.stringify(first))
})

void test('a config file cannot read .env or any environment value', async () => {
  const peek = [
    `import { readFileSync } from 'node:fs'`,
    `import { join } from 'node:path'`,
    `import { defineConnections } from 'BAORI'`,
    `export const c = defineConnections({ seen: { driver: 'fakes' } })`,
    `if (Object.keys(process.env).some((name) => name.startsWith('SENTINEL'))) throw new Error('env seen')`,
    `let read = true`,
    `try { readFileSync(join(import.meta.dirname, '..', '.env')) } catch { read = false }`,
    `if (read) throw new Error('read .env')`,
    '',
  ].join('\n')
  process.env.SENTINEL_PEEK = 'sentinel-process-value'
  try {
    const { connections } = await within(
      { 'config/connections.ts': peek, '.env': 'A=1\n' },
      runConfig,
    )
    assert.deepEqual(Object.keys(connections.connections), ['seen'])
  } finally {
    Reflect.deleteProperty(process.env, 'SENTINEL_PEEK')
  }
})
