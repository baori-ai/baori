import type { ConnectorTool } from '@baori/contract'

import {
  operationClash,
  operationNoName,
  operationUnknown,
  renameBad,
  renameClash,
} from '../../errors/connectors/operations.js'
import type { ToolEntries } from '../compile-tools.js'
import { digestOf } from '../tool-hash.js'
import { grantName } from '../tool-name.js'
import { inputSchema, outputSchema } from './input-schema.js'
import { requestOf } from './request-map.js'
import type { ApiSpec } from './read-spec.js'
import { isObject } from './schema.js'
import { serverRefusal } from './servers.js'

type Json = Readonly<Record<string, unknown>>

const METHODS = ['get', 'head', 'post', 'put', 'patch', 'delete', 'options', 'trace'] as const
const READS = new Set(['GET', 'HEAD'])
const TOOL = /^[a-z][a-z0-9-]{0,63}$/u

/** A name in kebab case: camel humps, underscores, slashes, braces and spaces become hyphens. */
export function kebab(name: string): string {
  return name
    .replace(/([a-z0-9])([A-Z])/gu, '$1-$2')
    .replace(/[^A-Za-z0-9]+/gu, '-')
    .toLowerCase()
    .replace(/^-|-$/gu, '')
}

/** One operation of a description, before the connection's exclude and rename are applied. */
export interface Operation {
  /** How a sentence names it: its operationId, or its method and path. */
  readonly shown: string
  /** Its tool name: the operationId in kebab case, or the method and the path. */
  readonly name: string
  readonly method: string
  readonly path: string
  readonly shared: unknown
  readonly body: Json
  /** The servers the operation or its path names for itself, which a package tool may use. */
  readonly servers: unknown
}

interface Place {
  readonly item: Json
  readonly path: string
}

function operationAt(spec: ApiSpec, { item, path }: Place, method: string): Operation | undefined {
  const body = item[method]
  if (!isObject(body)) return undefined
  const id = typeof body.operationId === 'string' ? body.operationId : ''
  const shown = id === '' ? `${method.toUpperCase()} ${path}` : id
  const name = kebab(id === '' ? `${method} ${path}` : id)
  if (!TOOL.test(name)) throw operationNoName(spec.connection, shown)
  const servers = body.servers ?? item.servers
  const shared = item.parameters
  return { shown, name, method: method.toUpperCase(), path, shared, body, servers }
}

/** Every operation of a description, by path and then in the fixed order of the methods. */
export function operationsOf(spec: ApiSpec): Operation[] {
  const paths = isObject(spec.document.paths) ? spec.document.paths : {}
  return Object.keys(paths)
    .sort()
    .flatMap((path) => {
      const item = spec.whole(paths[path])
      if (!isObject(item)) return []
      return METHODS.map((method) => operationAt(spec, { item, path }, method)).filter(
        (found): found is Operation => found !== undefined,
      )
    })
}

/** What a connection says about its operations: which to leave out and which to rename. */
export interface Choices {
  readonly exclude?: unknown
  readonly rename?: unknown
}

interface Picked {
  readonly out: ReadonlySet<Operation>
  readonly renamed: ReadonlyMap<Operation, string>
}

function picked(connection: string, all: readonly Operation[], choices: Choices): Picked {
  const known = all.map(({ name }) => name)
  const find = (setting: string, name: string): Operation => {
    const found = all.find((one) => one.name === name || one.shown === name)
    if (found === undefined) throw operationUnknown({ connection, setting, name, known })
    return found
  }
  const excluded = Array.isArray(choices.exclude) ? (choices.exclude as unknown[]) : []
  const renamed = new Map<Operation, string>()
  for (const [from, to] of Object.entries(isObject(choices.rename) ? choices.rename : {})) {
    const operation = find('rename', from)
    if (typeof to !== 'string' || !TOOL.test(to)) throw renameBad(connection, operation.shown, to)
    renamed.set(operation, to)
  }
  return { out: new Set(excluded.map((name) => find('exclude', String(name)))), renamed }
}

function chosen(
  spec: ApiSpec,
  all: readonly Operation[],
  choices: Choices,
): Map<string, Operation> {
  const { connection } = spec
  const { out, renamed } = picked(connection, all, choices)
  const tools = new Map<string, Operation>()
  for (const operation of all.filter((one) => !out.has(one))) {
    const tool = renamed.get(operation) ?? operation.name
    const first = tools.get(tool)
    const moved = [operation, first].find((one) => one !== undefined && renamed.has(one))
    if (first !== undefined && moved !== undefined) throw renameClash(connection, moved.shown, tool)
    if (first !== undefined) throw operationClash(connection, [first.shown, operation.shown], tool)
    tools.set(tool, operation)
  }
  return tools
}

/** One tool of an operation: its description and schemas, read for GET and HEAD and write otherwise. */
export function toolOf(connection: string, name: string, operation: Operation): ConnectorTool {
  const { method, path, body } = operation
  const stated = [body.summary, body.description].find(
    (text): text is string => typeof text === 'string' && text.trim() !== '',
  )
  const described = {
    description: stated?.trim() ?? `${method} ${path}`,
    input: inputSchema(operation.shared, body),
    output: outputSchema(body),
    method,
    path,
  }
  return {
    connection,
    source: 'openapi',
    access: READS.has(method) ? 'read' : 'write',
    ...described,
    hash: digestOf({ name, ...described }),
    request: requestOf(operation.shared, body),
  } as ConnectorTool
}

/**
 * One tool per operation of an API description, with no model asked: GET and HEAD read, every
 * other method writes, and nothing a connection says can change that. Its exclude and rename may
 * name only operations the description holds, and no two tools may end with one name.
 */
export function openapiTools(spec: ApiSpec, choices: Choices): ToolEntries {
  const tools = chosen(spec, operationsOf(spec), choices)
  const refused = serverRefusal(spec)
  return [...tools].map(([name, operation]): readonly [string, ConnectorTool] => {
    const tool = toolOf(spec.connection, name, operation)
    return [
      grantName(spec.connection, name),
      refused === undefined ? tool : { ...tool, request: { refused } },
    ]
  })
}
