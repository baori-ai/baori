import type { Connection, ConnectorTool } from '@baori/contract'

import { badSetting } from '../../errors/config/connections.js'
import type { ToolEntries } from '../compile-tools.js'
import { isObject } from '../openapi/schema.js'
import { digestOf } from '../tool-hash.js'
import { grantName } from '../tool-name.js'
import { checkStatement, type Checked } from './statement-checks.js'
import type { SqlType } from './statement-types.js'
import type { Dialect } from './statement-sql.js'

const FILE = 'config/connections.ts'
const HOST = /^[a-z0-9](?:[a-z0-9.-]{0,252}[a-z0-9])?$|^[0-9a-f:]+$/u

const SCHEMAS: Readonly<Record<SqlType, Readonly<Record<string, unknown>>>> = {
  text: { type: 'string' },
  integer: { type: 'integer' },
  bigint: { type: 'integer' },
  numeric: { type: 'number' },
  boolean: { type: 'boolean' },
  date: { type: 'string', format: 'date' },
  timestamptz: { type: 'string', format: 'date-time' },
  uuid: { type: 'string', format: 'uuid' },
  jsonb: {},
  decimal: { type: 'string', pattern: '^-?[0-9]+(\\.[0-9]+)?$' },
  double: { type: 'number' },
  datetime: { type: 'string', format: 'date-time' },
  bit: { type: 'integer', minimum: 0 },
  binary: { type: 'string', pattern: '^[A-Za-z0-9+/]*={0,2}$' },
  json: {},
}

const PORTS: Readonly<Record<Dialect, number>> = { postgres: 5432, mysql: 3306 }
const ADDRESS: Readonly<Record<Dialect, string>> = { postgres: 'url', mysql: 'dsn' }

const nullable = (type: SqlType): Record<string, unknown> => {
  const schema = SCHEMAS[type]
  return typeof schema.type === 'string'
    ? { ...schema, type: [schema.type, 'null'] }
    : { ...schema }
}

/**
 * Whether a connection is a database connection with statements, the connector one: a postgres
 * connection that declares statements, or any mysql connection, which is never a store.
 */
export const hasStatements = (connection: Connection): boolean =>
  connection.driver === 'mysql' ||
  (connection.driver === 'postgres' && connection.settings.statements !== undefined)

const dialectOf = (connection: Connection): Dialect =>
  connection.driver === 'mysql' ? 'mysql' : 'postgres'

function inputOf({ params }: Checked): ConnectorTool['input'] {
  const properties = Object.fromEntries(params.map(({ name, type }) => [name, SCHEMAS[type]]))
  const required = params.map(({ name }) => name).sort()
  return { type: 'object', additionalProperties: false, required, properties }
}

function outputOf({ columns, maxRows, examples }: Checked): ConnectorTool['output'] {
  const properties = Object.fromEntries(
    Object.entries(columns).map(([name, { type, dataClass }]) => [
      name,
      { ...nullable(type), dataClass },
    ]),
  )
  const row = { type: 'object', additionalProperties: false, properties }
  const rows = { type: 'array', maxItems: maxRows, items: row }
  const count = { type: 'integer', minimum: 0 }
  const shown =
    examples === undefined ? {} : { examples: [{ rows: examples, rowCount: examples.length }] }
  return {
    type: 'object',
    additionalProperties: false,
    required: ['rows', 'rowCount'],
    properties: { rows, rowCount: count },
    ...shown,
  }
}

function toolOf(connection: string, checked: Checked): ConnectorTool {
  const { dialect, name, access, description, sql, params, maxRows, maxBytes, timeout, columns } =
    checked
  const types = Object.fromEntries(Object.entries(columns).map(([key, { type }]) => [key, type]))
  const statement = {
    ...(dialect === 'mysql' && { dialect }),
    sql,
    params: params.map((param) => ({ ...param })),
    maxRows,
    maxBytes,
    timeout,
    columns: types,
  }
  const input = inputOf(checked)
  const output = outputOf(checked)
  const hash = digestOf({ name, description, input, output, statement })
  return { connection, source: 'package', access, description, input, output, hash, statement }
}

/** The statements a postgres or mysql connection declares, each checked, sorted by name. */
function statementsOf(name: string, connection: Connection): Checked[] {
  const { statements } = connection.settings
  if (!isObject(statements) || Object.keys(statements).length === 0)
    throw badSetting(FILE, name, 'has statements that name no statement')
  return Object.entries(statements)
    .sort(([a], [b]) => (a < b ? -1 : 1))
    .map((entry) =>
      checkStatement(name, entry, { live: connection.live, dialect: dialectOf(connection) }),
    )
}

/** The tools of a database connection with statements: one <connection>/<statement> per statement. */
export function statementTools(name: string, connection: Connection): ToolEntries {
  return statementsOf(name, connection).map((checked) => [
    grantName(name, checked.name),
    toolOf(name, checked),
  ])
}

/**
 * A postgres or mysql connection with statements as the guard needs it: the one host and port its
 * url or dsn must name, given plainly, which become its only host and its database endpoint, and
 * statements the build accepts. The store's postgres connection, with no statements, is left as it is.
 */
export function databaseConnection(name: string, connection: Connection): Connection {
  const dialect = dialectOf(connection)
  const { host, port } = connection.settings
  if (typeof host !== 'string' || !HOST.test(host))
    throw badSetting(
      FILE,
      name,
      `needs host: the plain database host its ${ADDRESS[dialect]} names, such as 'db.internal'`,
    )
  if (!Number.isInteger(port) || (port as number) < 1 || (port as number) > 65_535)
    throw badSetting(
      FILE,
      name,
      `needs port: the database port its ${ADDRESS[dialect]} names, such as ${String(PORTS[dialect])}`,
    )
  statementsOf(name, connection)
  return { ...connection, hosts: [host], [dialect]: { host, port: port as number } }
}
