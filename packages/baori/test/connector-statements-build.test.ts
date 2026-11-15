import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import type { Connections, ConnectorTool } from '@baori/contract'

import { connectorFindings } from '../src/connector/suite.js'
import { runConfig } from '../src/compile/config/run-config.js'
import { connectorAnswer, useAnswers } from '../src/connectors/fakes/answer.js'
import { packageTools } from '../src/connectors/package/package-tools.js'
import { connectorPackages } from '../src/connectors/package/registry.js'
import { sqlShape } from '../src/connectors/statements/statement-sql.js'
import { setToolTable } from '../src/connectors/tool-table.js'
import { connectionsFile, within } from './config-support.js'

const NAME = '@baori/connector-postgres'
const folder = join(import.meta.dirname, '..', '..', 'connector-postgres')
const own = (file: string): string => readFileSync(join(folder, file), 'utf8')

const FIND = `'find-orders': { access: 'read', sql: 'SELECT id, status FROM orders WHERE status = $1', params: [{ name: 'status', type: 'text' }], maxRows: 50, maxBytes: 65536, timeout: '5s', columns: { id: { type: 'bigint', dataClass: 'public' }, status: { type: 'text', dataClass: 'internal' } }, examples: [{ id: 7, status: 'open' }] }`
const CLOSE = `'close-order': { access: 'write', sql: 'UPDATE orders SET status = $2 WHERE id = $1', params: [{ name: 'id', type: 'bigint' }, { name: 'status', type: 'text' }], maxRows: 1, maxBytes: 1024, timeout: '2s' }`
const COUNT = `'count-orders': { access: 'read', sql: 'SELECT count(*) AS total FROM orders', maxRows: 1, maxBytes: 1024, timeout: '1s', columns: { total: { type: 'bigint', dataClass: 'internal' } } }`

const orders = (statements: string, more = ''): string =>
  `orders: { driver: 'postgres', url: env('ORDERS_DATABASE_URL'), host: 'db.internal.example', port: 5432, ${more} statements: { ${statements} } }`

const project = (connections: string): Record<string, string> => ({
  'package.json': JSON.stringify({ name: 'desk', dependencies: { [NAME]: '*' } }),
  [`node_modules/${NAME}/package.json`]: own('package.json'),
  [`node_modules/${NAME}/openapi.json`]: own('openapi.json'),
  [`node_modules/${NAME}/fake.js`]: own('fake.js'),
  'config/connections.ts': connectionsFile(`{ ${connections} }`),
})

const built = async (root: string): Promise<Connections> => (await runConfig(root)).connections

const toolsOf = async (root: string): Promise<Map<string, ConnectorTool>> =>
  new Map(packageTools(await built(root), connectorPackages(root)))

void test('AC-40: each statement becomes <connection>/<statement> with its schemas, access and a data class per column', () =>
  within(project(orders([FIND, CLOSE].join(', '))), async (root) => {
    const connections = await built(root)
    assert.deepEqual(connections.connections.orders?.hosts, ['db.internal.example'])
    assert.deepEqual(connections.connections.orders.postgres, {
      host: 'db.internal.example',
      port: 5432,
    })
    const tools = await toolsOf(root)
    assert.deepEqual([...tools.keys()], ['orders/close-order', 'orders/find-orders'])
    const find = tools.get('orders/find-orders')
    assert.equal(find?.access, 'read')
    assert.deepEqual(find.input.required, ['status'])
    const row = (find.output.properties as { rows: { items: { properties: object } } }).rows.items
    assert.deepEqual(row.properties, {
      id: { type: ['integer', 'null'], dataClass: 'public' },
      status: { type: ['string', 'null'], dataClass: 'internal' },
    })
    assert.deepEqual(find.statement?.params, [{ name: 'status', type: 'text' }])
    assert.equal(find.statement.timeout, 5000)
    const close = tools.get('orders/close-order')
    assert.equal(close?.access, 'write')
    assert.deepEqual(
      close.statement?.params.map(({ name }) => name),
      ['id', 'status'],
    )
  }))

void test('AC-40: editing the SQL of a statement changes its tool hash', async () => {
  const hashOf = async (sql: string): Promise<string | undefined> =>
    within(project(orders(FIND.replace('status = $1', sql))), async (root) => {
      return (await toolsOf(root)).get('orders/find-orders')?.hash
    })
  assert.notEqual(await hashOf('status = $1'), await hashOf('status = $1 AND id > 0'))
})

void test('AC-41: a statement with no row, size or time limit, or another broken declaration, stops the build', async () => {
  const refused: [string, RegExp][] = [
    [FIND.replace('maxRows: 50, ', ''), /has no row limit/u],
    [FIND.replace('maxBytes: 65536, ', ''), /has no size limit/u],
    [FIND.replace("timeout: '5s', ", ''), /has no time limit/u],
    [FIND.replace('status = $1', 'status = $1; DROP TABLE orders'), /more than one command/u],
    [
      FIND.replace('status = $1', 'status = $1 AND id = $2'),
      /names \$2, which no parameter fills/u,
    ],
    [FIND.replace('status = $1', 'status = 1'), /parameter status, used as no \$n/u],
    [FIND.replace(", dataClass: 'internal'", ''), /column status no data class/u],
    [FIND.replace('maxBytes: 65536', 'maxBytes: 16777217'), /maxBytes above live.maxAnswer/u],
    [FIND.replace("timeout: '5s'", "timeout: '31s'"), /timeout above the live timeout/u],
    [FIND.replace("access: 'read'", "access: 'maybe'"), /not marked read or write/u],
    [FIND.replace("type: 'text' }]", "type: 'money' }]"), /parameter status no type/u],
    [FIND.replace('[{ id: 7', '[{ other: 1, id: 7'), /column other, which it does not declare/u],
  ]
  for (const [statement, words] of refused) {
    await within(project(orders(statement)), async (root) => {
      await assert.rejects(built(root), words)
    })
  }
})

void test('AC-41: limits within a wider live policy build, and a semicolon inside quoted text is one command', async () => {
  const wide = FIND.replace('maxBytes: 65536', 'maxBytes: 4194304').replace("'5s'", "'2m'")
  await within(
    project(orders(wide, "live: { maxAnswer: 4194304, timeout: '2m' },")),
    async (root) => {
      assert.equal((await toolsOf(root)).get('orders/find-orders')?.statement?.timeout, 120_000)
    },
  )
  assert.equal(sqlShape("SELECT ';' -- a; b\n /* c; */ , $tag$d;$tag$ FROM t;").commands, 1)
  assert.deepEqual([...sqlShape('SELECT "a;" FROM t WHERE x = $1').placeholders], [1])
})

void test('AC-51: on fakes a statement answers its example rows, or rows made from its column types', () =>
  within(project(orders([FIND, COUNT].join(', '))), async (root) => {
    const tools = await toolsOf(root)
    setToolTable({ format: 1, tools: Object.fromEntries(tools) })
    useAnswers(root)
    const find = await connectorAnswer('orders/find-orders', { status: 'open' })
    assert.deepEqual(find, {
      output: { rows: [{ id: 7, status: 'open' }], rowCount: 1 },
      source: 'fake',
    })
    const count = await connectorAnswer('orders/count-orders', {})
    assert.deepEqual(count.output, { rows: [{ total: 1 }], rowCount: 1 })
  }))

void test('AC-39: the suite calls a statements package fake on every column type and finds a fake with no statement answer', async () => {
  assert.deepEqual(await connectorFindings(folder), [])
  const broken = {
    ...project(orders(FIND)),
    [`node_modules/${NAME}/fake.js`]: 'export default {}\n',
  }
  await within(broken, async (root) => {
    const findings = await connectorFindings(join(root, 'node_modules', NAME))
    assert.deepEqual(
      findings.map(({ tool }) => tool),
      ['every-type', 'with-examples', 'write-one'],
    )
    setToolTable({ format: 1, tools: Object.fromEntries(await toolsOf(root)) })
    useAnswers(root)
    await assert.rejects(Promise.resolve(connectorAnswer('orders/find-orders', {})), /fake/u)
  })
})
