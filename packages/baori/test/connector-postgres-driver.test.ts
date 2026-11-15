import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkConnections } from '@baori/contract'

import { runConfig } from '../src/compile/config/run-config.js'
import { drivers, registerDrivers } from '../src/connections/drivers.js'
import { asPackageDriver, connectorPackages } from '../src/connectors/package/registry.js'
import { packageSettings } from '../src/connectors/package/package-connection.js'
import { packageTools } from '../src/connectors/package/package-tools.js'
import { connectionsFile, within } from './config-support.js'

const NAME = '@baori/connector-postgres'
const folder = join(import.meta.dirname, '..', '..', 'connector-postgres')
const own = (file: string): string => readFileSync(join(folder, file), 'utf8')

const STORE = "store: { driver: 'postgres', url: env('STORE_DATABASE_URL') }"
const ORDERS = `orders: { driver: 'postgres', url: env('ORDERS_DATABASE_URL'), host: '10.0.0.5', port: 6432, statements: { 'count-orders': { access: 'read', sql: 'SELECT count(*) AS total FROM orders', maxRows: 1, maxBytes: 1024, timeout: '1s', columns: { total: { type: 'bigint', dataClass: 'internal' } } } } }`

const storeFile = (connection: string): string =>
  `import { defineStore } from 'BAORI'\n\nexport const s = defineStore({ connection: '${connection}' })\n`

const project = (store = 'store', installed = true): Record<string, string> => ({
  'package.json': JSON.stringify({
    name: 'desk',
    dependencies: installed ? { [NAME]: '*' } : {},
  }),
  ...(installed && {
    [`node_modules/${NAME}/package.json`]: own('package.json'),
    [`node_modules/${NAME}/openapi.json`]: own('openapi.json'),
    [`node_modules/${NAME}/fake.js`]: own('fake.js'),
  }),
  'config/connections.ts': connectionsFile(`{ ${STORE}, ${ORDERS} }`),
  'config/store.ts': storeFile(store),
})

void test('AC-49: one project holds the store postgres connection and a postgres connection with statements', () =>
  within(project(), async (root) => {
    const compiled = await runConfig(root)
    assert.deepEqual(compiled.compiledStore, { store: 1, connection: 'store' })
    const { store, orders } = compiled.connections.connections
    assert.deepEqual(store, {
      driver: 'postgres',
      settings: {},
      env: [{ setting: 'url', key: 'STORE_DATABASE_URL', fallback: false }],
    })
    assert.deepEqual(orders?.postgres, { host: '10.0.0.5', port: 6432 })
    assert.equal(checkConnections(compiled.connections).ok, true)
    const tools = packageTools(compiled.connections, connectorPackages(root))
    assert.deepEqual(
      tools.map(([name]) => name),
      ['orders/count-orders'],
    )
  }))

void test('AC-49: the package never overwrites the built-in postgres driver', () =>
  within(project(), (root) => {
    const builtIn = drivers.get('postgres')
    registerDrivers(
      connectorPackages(root).map(({ block }) => asPackageDriver(packageSettings(block))),
    )
    assert.equal(drivers.get('postgres'), builtIn)
    assert.deepEqual(builtIn?.accepts, ['url', 'host', 'port', 'statements'])
    assert.equal(builtIn.secret('url'), true)
    assert.equal(builtIn.secret('statements'), false)
    return Promise.resolve()
  }))

void test('AC-49: statements without the package, or a store naming the statements connection, stop the build', async () => {
  await within(project('store', false), async (root) => {
    await assert.rejects(runConfig(root), /need the package @baori\/connector-postgres/u)
  })
  await within(project('orders'), async (root) => {
    await assert.rejects(runConfig(root), /declares statements, so it is no store/u)
  })
})

void test('AC-49: a statements connection needs the plain host and port its url names', async () => {
  for (const [changed, words] of [
    [ORDERS.replace("host: '10.0.0.5', ", ''), /needs host/u],
    [ORDERS.replace('port: 6432, ', ''), /needs port/u],
    [ORDERS.replace("host: '10.0.0.5'", "host: 'db.example/x'"), /needs host/u],
  ] as const) {
    const files = {
      ...project(),
      'config/connections.ts': connectionsFile(`{ ${STORE}, ${changed} }`),
    }
    await within(files, async (root) => {
      await assert.rejects(runConfig(root), words)
    })
  }
})
