import type { Connections, ConnectorMetadata, ConnectorTool } from '@baori/contract'

import {
  connectorBlockBad,
  packageOperationUnknown,
  packageReadWrites,
} from '../../errors/connectors/packages.js'
import type { ToolEntries } from '../compile-tools.js'
import { operationsOf, toolOf, type Operation } from '../openapi/operations.js'
import { readSpec } from '../openapi/read-spec.js'
import { addresseesOf } from '../addressees.js'
import { isObject } from '../openapi/schema.js'
import { serverRefusal } from '../openapi/servers.js'
import { digestOf } from '../tool-hash.js'
import { grantName } from '../tool-name.js'
import { allowedValues, allowTool, settledInput } from './package-allow.js'
import { hasStatements, statementTools } from '../statements/statement-tools.js'
import { composed } from './package-options.js'
import { packageRequest } from './package-request.js'
import { withServer } from './package-server.js'
import type { ConnectorPackage } from './registry.js'

type Declared = ConnectorMetadata['tools'][string]
type Classes = Readonly<Record<string, string>>

const READS = new Set(['GET', 'HEAD'])

/** A schema with the data class of each named field set on the property of that name, at any depth. */
export function classed(schema: unknown, classes: Classes): unknown {
  if (Array.isArray(schema)) return schema.map((part) => classed(part, classes))
  if (!isObject(schema)) return schema
  const parts = Object.entries(schema).map(([key, value]): [string, unknown] => {
    if (key !== 'properties' || !isObject(value)) return [key, classed(value, classes)]
    const fields = Object.entries(value).map(([field, inner]): [string, unknown] => {
      const known = Object.hasOwn(classes, field) ? classes[field] : undefined
      const deep = classed(inner, classes)
      return [field, known !== undefined && isObject(deep) ? { ...deep, dataClass: known } : deep]
    })
    return [key, Object.fromEntries(fields)]
  })
  return Object.fromEntries(parts)
}

/** The input field a tool requires that the input of its operation does not hold, or nothing. */
export function unknownRequired(
  input: unknown,
  required: readonly string[] = [],
): string | undefined {
  const properties = isObject(input) && isObject(input.properties) ? input.properties : {}
  return required.find((field) => !Object.hasOwn(properties, field))
}

/** An input schema that also requires the fields a tool names. It narrows and never widens. */
export function narrowed(input: unknown, required: readonly string[] = []): unknown {
  if (!isObject(input) || required.length === 0) return input
  const stated = Array.isArray(input.required) ? (input.required as string[]) : []
  return { ...input, required: [...new Set([...stated, ...required])].sort() }
}

interface Source {
  readonly pack: ConnectorPackage
  readonly connection: string
  readonly settings: Readonly<Record<string, unknown>>
  readonly operations: readonly Operation[]
  readonly refused: string | undefined
}

function operationOf(
  { pack, operations }: Pick<Source, 'pack' | 'operations'>,
  tool: string,
  declared: Declared,
): Operation {
  const operation = operations.find(({ shown }) => shown === declared.operation)
  if (operation !== undefined) return operation
  const known = operations.map(({ shown }) => shown)
  throw packageOperationUnknown({ name: pack.name, tool, operation: declared.operation, known })
}

/** Stops the build when a tool requires, or pages by, an input field its operation does not take. */
function checkInputFields(pack: string, tool: readonly [string, Declared], input: unknown): void {
  const [name, { required, pages }] = tool
  const checks = [
    ['requires', required],
    ['pages by', pages && [pages.bookmark]],
  ] as const
  for (const [verb, fields] of checks) {
    const unknown = unknownRequired(input, fields)
    if (unknown === undefined) continue
    const why = `tool ${name} ${verb} the input field ${unknown}, which its operation does not take`
    throw connectorBlockBad(pack, why)
  }
}

function packageTool(
  { pack, connection, settings, operations, refused }: Source,
  [name, declared]: readonly [string, Declared],
): ConnectorTool {
  const operation = operationOf({ pack, operations }, name, declared)
  const queries = declared.query === true && operation.method === 'POST'
  if (declared.access === 'read' && !READS.has(operation.method) && !queries) {
    throw packageReadWrites(pack.name, name, operation.method)
  }
  const made = toolOf(connection, name, operation)
  const { description, method, path } = made
  checkInputFields(pack.name, [name, declared], made.input)
  const needed = narrowed(made.input, declared.required)
  const input = classed(needed, declared.fields) as ConnectorTool['input']
  const output = classed(made.output, declared.fields) as ConnectorTool['output']
  const described = { description, input, output, method, path }
  return {
    connection,
    source: 'package',
    access: declared.access,
    ...described,
    input: settledInput({ block: pack.block, connection, tool: name }, settings, input),
    hash: digestOf({ name, ...described }),
    ...addresseesOf(declared),
    ...(declared.pages === undefined ? {} : { pages: declared.pages }),
    request: withServer(
      { pack, operations },
      composed(
        packageRequest(refused === undefined ? made.request : { refused }, pack.block, declared),
        declared.compose,
      ),
      [name, declared],
    ),
  } as ConnectorTool
}

/**
 * The tools one connector package gives a connection: only those its block declares, each made
 * from its operation in the package's description, read as data, with the access and the data
 * classes the block declares. A tool declared read on an operation that writes stops the build.
 */
export function toolsOfPackage(
  connection: string,
  pack: ConnectorPackage,
  settings: Readonly<Record<string, unknown>> = {},
): ToolEntries {
  const spec = readSpec(pack.folder, connection, pack.block.description)
  const refused = serverRefusal(spec, pack.block.siteHost)
  const source = { pack, connection, settings, operations: operationsOf(spec), refused }
  const values = allowedValues(pack.block, connection, settings)
  return Object.entries(pack.block.tools)
    .sort(([a], [b]) => (a < b ? -1 : 1))
    .map((entry): readonly [string, ConnectorTool] => [
      grantName(connection, entry[0]),
      allowTool(pack.block, values, packageTool(source, entry)),
    ])
}

/** The tools of every connection whose driver is a connector package, sorted by connection. */
export function packageTools(
  connections: Connections,
  packages: readonly ConnectorPackage[],
): ToolEntries {
  const byDriver = new Map(packages.map((pack) => [pack.block.driver, pack]))
  return Object.keys(connections.connections)
    .sort()
    .flatMap((name) => {
      const connection = connections.connections[name]
      const pack = byDriver.get(connection?.driver ?? '')
      if (pack === undefined || connection === undefined) return []
      if (pack.block.statements === true)
        return hasStatements(connection) ? statementTools(name, connection) : []
      const fromEnv = connection.env.map(({ setting }): [string, null] => [
        setting.split('.')[0] ?? '',
        null,
      ])
      return toolsOfPackage(name, pack, { ...Object.fromEntries(fromEnv), ...connection.settings })
    })
}
