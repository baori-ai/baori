import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkConnections, type Connections, type ConnectorTool } from '@baori/contract'

import { runConfig } from '../src/compile/config/run-config.js'
import { connectorAnswer, useAnswers } from '../src/connectors/fakes/answer.js'
import { packageTools } from '../src/connectors/package/package-tools.js'
import { connectorPackages } from '../src/connectors/package/registry.js'
import { checkStatement } from '../src/connectors/statements/statement-checks.js'
import { sqlShape } from '../src/connectors/statements/statement-sql.js'
import { setToolTable } from '../src/connectors/tool-table.js'
import { connectionsFile, within } from './config-support.js'

const NAME = '@baori/connector-mysql'
const folder = join(import.meta.dirname, '..', '..', 'connector-mysql')
const own = (file: string): string => readFileSync(join(folder, file), 'utf8')

const COLUMNS = `columns: { id: { type: 'bigint', dataClass: 'public' }, price: { type: 'decimal', dataClass: 'internal' }, at: { type: 'datetime', dataClass: 'internal' }, flags: { type: 'bit', dataClass: 'internal' }, paid: { type: 'boolean', dataClass: 'internal' }, photo: { type: 'binary', dataClass: 'personal' } }`
const FIND = `'find-orders': { access: 'read', sql: 'SELECT id, price, at, flags, paid, photo FROM orders WHERE status = ? AND region = ?', params: [{ name: 'status', type: 'text' }, { name: 'region', type: 'text' }], maxRows: 5, maxBytes: 65536, timeout: '5s', ${COLUMNS} }`

const sales = (statements: string): string =>
  `sales: { driver: 'mysql', dsn: env('SALES_MYSQL_DSN'), host: '10.0.0.7', port: 3306, statements: { ${statements} } }`

const project = (connections: string, installed = true): Record<string, string> => ({
  'package.json': JSON.stringify({ name: 'desk', dependencies: installed ? { [NAME]: '*' } : {} }),
  ...(installed && {
    [`node_modules/${NAME}/package.json`]: own('package.json'),
    [`node_modules/${NAME}/openapi.json`]: own('openapi.json'),
    [`node_modules/${NAME}/fake.js`]: own('fake.js'),
  }),
  'config/connections.ts': connectionsFile(`{ ${connections} }`),
})

const built = async (root: string): Promise<Connections> => (await runConfig(root)).connections

const toolsOf = async (root: string): Promise<Map<string, ConnectorTool>> =>
  new Map(packageTools(await built(root), connectorPackages(root)))

void test('AC-39: a mysql connection compiles to its one host and port, and its statements to mysql tools', () =>
  within(project(sales(FIND)), async (root) => {
    const connections = await built(root)
    assert.equal(checkConnections(connections).ok, true)
    assert.deepEqual(connections.connections.sales?.mysql, { host: '10.0.0.7', port: 3306 })
    assert.deepEqual(connections.connections.sales.hosts, ['10.0.0.7'])
    const find = (await toolsOf(root)).get('sales/find-orders')
    assert.equal(find?.statement?.dialect, 'mysql')
    assert.deepEqual(
      find.statement.params.map(({ name }) => name),
      ['status', 'region'],
    )
  }))

void test('AC-37: a statement whose ? placeholders do not match its parameters is refused at build', async () => {
  const refused: [string, RegExp][] = [
    [FIND.replace(' AND region = ?', ''), /holds 1 \? placeholders but declares 2 parameters/u],
    [FIND.replace('region = ?', 'region = ? AND id > ?'), /holds 3 \? placeholders/u],
    [FIND.replace("type: 'bigint'", "type: 'timestamptz'"), /column id no type of text, integer/u],
    [FIND.replace('region = ?', 'region = ?; DELETE FROM orders'), /more than one command/u],
  ]
  for (const [statement, words] of refused) {
    await within(project(sales(statement)), async (root) => {
      await assert.rejects(built(root), words)
    })
  }
  assert.equal(sqlShape("SELECT 'it\\'s ?', `a?` FROM t # ?\nWHERE x = ? -- ?", 'mysql').marks, 1)
  assert.equal(sqlShape('SELECT 1 /* ? */ FROM t WHERE a = ?--?', 'mysql').marks, 2)
})

const statement = (sql: string, access = 'read') =>
  checkStatement('sales', ['probe', { access, sql, maxRows: 5, maxBytes: 1024, timeout: '5s' }], {
    live: undefined,
    dialect: 'mysql',
  })

void test('AC-33: a mysql statement with DDL, locks, server files, waits or variables is refused', () => {
  const refused: [string, RegExp][] = [
    ['DROP TABLE orders', /holds DDL/u],
    ['CREATE TABLE copy AS SELECT * FROM orders', /holds DDL/u],
    ['ALTER TABLE orders ADD note text', /holds DDL/u],
    ['TRUNCATE TABLE orders', /holds DDL/u],
    ['truncate orders', /holds DDL/u],
    ['RENAME TABLE orders TO old', /holds DDL/u],
    ['LOCK TABLES orders READ', /LOCK TABLES/u],
    ['UNLOCK TABLES', /LOCK TABLES/u],
    ["SELECT id FROM orders INTO OUTFILE '/tmp/x'", /INTO OUTFILE/u],
    ["SELECT id FROM orders INTO DUMPFILE '/tmp/x'", /INTO OUTFILE/u],
    ["LOAD DATA INFILE '/tmp/x' INTO TABLE orders", /LOAD DATA/u],
    ["SELECT GET_LOCK('x', 30)", /GET_LOCK/u],
    ["SELECT RELEASE_LOCK('x')", /GET_LOCK/u],
    ['SELECT SLEEP (30)', /SLEEP or BENCHMARK/u],
    ["SELECT BENCHMARK(1000000, MD5('x'))", /SLEEP or BENCHMARK/u],
    ['SET GLOBAL max_connections = 1', /global or session variable/u],
    ['SET SESSION sql_mode = ?', /global or session variable/u],
    ['SELECT @@session.sql_mode := 1', /global or session variable/u],
    ['HANDLER orders OPEN', /holds HANDLER/u],
  ]
  for (const [sql, words] of refused) {
    for (const access of ['read', 'write']) assert.throws(() => statement(sql, access), words, sql)
  }
})

void test('AC-33: a mysql read that writes or calls a procedure is refused, and a write may', () => {
  for (const sql of [
    'DELETE FROM orders WHERE id = ?',
    'UPDATE orders SET paid = 1 WHERE id = ?',
    'INSERT INTO orders (id) VALUES (?)',
    'REPLACE INTO orders (id) VALUES (?)',
    'WITH old AS (SELECT id FROM orders) UPDATE orders SET paid = 1',
    'CALL close_orders(?)',
  ]) {
    assert.throws(() => statement(sql), /is marked read but/u, sql)
    const marks = sqlShape(sql, 'mysql').marks
    if (marks === 0) assert.equal(statement(sql, 'write').dialect, 'mysql')
  }
})

void test('AC-33: a mysql executable comment is read as code, so it hides no refused form', () => {
  for (const sql of [
    'SELECT 1 /*!50000 ; DROP TABLE x */',
    '/*!50000 DROP TABLE x */',
    "SELECT id FROM orders /*! INTO OUTFILE '/tmp/x' */",
    'SELECT /*+ SLEEP(9) */ id FROM orders',
  ]) {
    assert.throws(() => statement(sql), /holds DDL|more than one command|INTO OUTFILE|SLEEP/u, sql)
  }
  assert.equal(sqlShape('SELECT /*+ BKA(t) */ id FROM t WHERE a = /*!50000 ? */', 'mysql').marks, 1)
  assert.equal(sqlShape('SELECT 1 /* DROP TABLE x */', 'mysql').code.includes('DROP'), false)
})

void test('AC-33: a mysql statement holding two commands is refused at build', () =>
  within(
    project(sales(FIND.replace('region = ?', 'region = ?; DROP TABLE orders'))),
    async (root) => {
      await assert.rejects(built(root), /more than one command/u)
    },
  ))

void test('AC-33: a clean mysql read and write still compile, with lookalike names allowed', () => {
  for (const sql of [
    "SELECT REPLACE(name, 'a', 'b'), TRUNCATE(price, 2), INSERT(name, 1, 1, 'x') FROM orders",
    "SELECT `drop`, `sleep` FROM orders WHERE note = 'DROP TABLE x' FOR UPDATE",
    'SELECT @@version, id FROM orders -- DROP TABLE x',
  ]) {
    assert.equal(statement(sql).access, 'read', sql)
  }
  assert.equal(statement('UPDATE orders SET paid = 1 WHERE id = 7', 'write').access, 'write')
  assert.equal(statement('INSERT INTO orders (id) VALUES (7)', 'write').access, 'write')
})

void test('AC-31: a mysql connection needs its package, a plain host and a port, and the dsn is a secret', async () => {
  await within(project(sales(FIND), false), async (root) => {
    await assert.rejects(built(root), /needs the package @baori\/connector-mysql/u)
  })
  for (const [changed, words] of [
    [sales(FIND).replace("host: '10.0.0.7', ", ''), /needs host: the plain database host its dsn/u],
    [sales(FIND).replace('port: 3306, ', ''), /such as 3306/u],
    [
      sales(FIND).replace("env('SALES_MYSQL_DSN')", "'root:pw@tcp(x:3306)/db'"),
      /secret setting dsn/u,
    ],
  ] as const) {
    await within(project(changed), async (root) => {
      await assert.rejects(built(root), words)
    })
  }
})

void test('AC-67: on fakes each mapped column answers a value its declared output accepts', () =>
  within(project(sales(FIND)), async (root) => {
    const tools = await toolsOf(root)
    setToolTable({ format: 1, tools: Object.fromEntries(tools) })
    useAnswers(root)
    const answer = await connectorAnswer('sales/find-orders', { status: 'open', region: 'eu' })
    const output = answer.output as { rows: Record<string, unknown>[] }
    const row = output.rows[0] ?? {}
    assert.deepEqual(row, {
      id: 1,
      price: '1.50',
      at: '2026-01-15T09:30:00Z',
      flags: 1,
      paid: true,
      photo: 'AAEC',
    })
    const declared = tools.get('sales/find-orders')?.output.properties as {
      rows: { items: { properties: Record<string, { pattern?: string }> } }
    }
    for (const [column, schema] of Object.entries(declared.rows.items.properties))
      if (schema.pattern !== undefined)
        assert.match(String(output.rows[0]?.[column]), new RegExp(schema.pattern, 'u'), column)
  }))
