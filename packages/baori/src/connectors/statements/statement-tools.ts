import type { Connection, ConnectorTool } from '@baori/contract'

import { badSetting } from '../../errors/config/connections.js'
import type { ToolEntries } from '../compile-tools.js'
import { isObject } from '../openapi/schema.js'
import { digestOf } from '../tool-hash.js'
import { grantName } from '../tool-name.js'
import { checkStatement, type Checked, type SqlType } from './statement-checks.js'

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
}

const nullable = (type: SqlType): Record<string, unknown> => {
  const schema = SCHEMAS[type]
  return typeof schema.type === 'string'
    ? { ...schema, type: [schema.type, 'null'] }
    : { ...schema }
}

/** Whether a connection is a postgres connection that declares statements, the connector one. */
export const hasStatements = (connection: Connection): boolean =>
  connection.driver === 'postgres' && connection.settings.statements !== undefined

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
  const { name, access, description, sql, params, maxRows, maxBytes, timeout, columns } = checked
  const types = Object.fromEntries(Object.entries(columns).map(([key, { type }]) => [key, type]))
  const statement = {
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

/** The statements a postgres connection declares, each checked, sorted by name. */
export function statementsOf(name: string, connection: Connection): Checked[] {
  const { statements } = connection.settings
  if (!isObject(statements) || Object.keys(statements).length === 0)
    throw badSetting(FILE, name, 'has statements that name no statement')
  return Object.entries(statements)
    .sort(([a], [b]) => (a < b ? -1 : 1))
    .map((entry) => checkStatement(name, entry, connection.live))
}

/** The tools of a postgres connection with statements: one <connection>/<statement> per statement. */
export function statementTools(name: string, connection: Connection): ToolEntries {
  return statementsOf(name, connection).map((checked) => [
    grantName(name, checked.name),
    toolOf(name, checked),
  ])
}

/**
 * A postgres connection with statements as the guard needs it: the one host and port its url
 * must name, given plainly, which become its only host and its postgres endpoint, and statements
 * the build accepts. The store's postgres connection, with no statements, is left as it is.
 */
export function postgresConnection(name: string, connection: Connection): Connection {
  const { host, port } = connection.settings
  if (typeof host !== 'string' || !HOST.test(host))
    throw badSetting(
      FILE,
      name,
      "needs host: the plain database host its url names, such as 'db.internal'",
    )
  if (!Number.isInteger(port) || (port as number) < 1 || (port as number) > 65_535)
    throw badSetting(FILE, name, 'needs port: the database port its url names, such as 5432')
  statementsOf(name, connection)
  return { ...connection, hosts: [host], postgres: { host, port: port as number } }
}
