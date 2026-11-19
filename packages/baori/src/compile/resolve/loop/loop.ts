import { connectorNotGranted } from '../../../errors/connectors/grants.js'
import { loopKeyClash, loopListNotList } from '../../../errors/loops/loops.js'
import { connectorToolName } from '../../../steps/connector-tool.js'
import type { Tool } from '../../../steps/Tool.js'
import { checkReads } from '../../reads.js'
import {
  compact,
  schemaAt,
  withKey,
  type Fields,
  type JsonSchema,
  type Scope,
} from '../../scope.js'
import { slotOf } from '../../unit.js'
import { declared, type KeyEntry, type Request, type Resolved } from '../request.js'
import { resolveStep } from '../step.js'

/** The names a loop's inner lines read beside the context before it. */
const loopNames: readonly string[] = ['item', 'carried']

const kept = (loop: string): string =>
  `which the loop ${loop} keeps for its item and its carried value`

/** A list mapping is one context path read as is: (c) => c.input.lines. */
const plainPath = /^\(?\s*(\w+)\s*\)?\s*=>\s*\1((\??\.\w+)+)$/

/** The context path a loop's list mapping names, refused when it is not one path or not a list. */
function listOf(request: Request): {
  readonly path: string
  readonly schema: JsonSchema | undefined
} {
  const { unit, line, scope } = request
  const { reads, source } = slotOf(unit, line, 'list')
  const [path] = reads
  const kind = line.node.kind
  if (reads.length !== 1 || path === undefined || !plainPath.test(source.trim())) {
    throw loopListNotList(
      line.where,
      kind,
      'its list mapping does not name one list in the context',
    )
  }
  checkReads(line.where, reads, scope)
  const schema = schemaAt(scope, path)
  if (schema !== undefined && schema.type !== 'array') {
    throw loopListNotList(line.where, kind, `${path} is not a list`)
  }
  return { path, schema }
}

/**
 * The connector read tool a loop reads its items from, page by page: refused when it is not a connector tool, when
 * it writes, or when agent.yaml does not grant it.
 */
function toolOf(request: Request, source: new () => object): string {
  const { where, node } = request.line
  const name = connectorToolName(source)
  if (name === undefined) {
    throw loopListNotList(
      where,
      node.kind,
      `${source.name} is not a connector tool, and a loop reads only those`,
    )
  }
  const { access } = new source() as Tool
  if (access !== 'read') {
    throw loopListNotList(
      where,
      node.kind,
      `${name} writes, and a loop reads its items only from a read tool`,
    )
  }
  if (request.unit.manifest.tools?.[name] === undefined) {
    const used = { name, connection: name.split('/')[0] ?? '', access }
    throw connectorNotGranted(declared(request, name), used)
  }
  return name
}

/** The item's schema, from the list's. */
function itemOf(list: JsonSchema | undefined): JsonSchema | undefined {
  const items = list?.items
  return typeof items === 'object' && items !== null ? (items as JsonSchema) : undefined
}

/** The inner lines of one item, in order: each sees the item and the lines before it in the same item. */
function inner(request: Request, start: Scope): { steps: Fields[]; keys: KeyEntry[] } {
  let scope = start
  const steps: Fields[] = []
  const keys: KeyEntry[] = []
  for (const entry of request.line.entries) {
    if (loopNames.includes(entry.where.key))
      throw loopKeyClash(entry.where, kept(request.line.where.key))
    const resolved = resolveStep({ ...request, line: entry, scope })
    steps.push(resolved.step)
    keys.push(...resolved.keys)
    scope = resolved.keys.reduce((next, [key, schema]) => withKey(next, key, schema), scope)
  }
  return { steps, keys }
}

/** Resolves an each or a reduce line: its list, its item key, its start and its inner steps. */
export function resolveLoop(request: Request): Resolved {
  const { line, scope } = request
  const { node, where } = line
  if (loopNames.includes(where.key)) throw loopKeyClash(where, kept(where.key))
  const tool = node.source === undefined ? undefined : toolOf(request, node.source)
  const list = tool === undefined ? listOf(request) : { path: undefined, schema: undefined }
  let itemScope = withKey(scope, 'item', itemOf(list.schema))
  if (node.kind === 'reduce') itemScope = withKey(itemScope, 'carried', undefined)
  const body = inner(request, itemScope)
  const entry: JsonSchema = {
    type: 'object',
    properties: Object.fromEntries(body.keys.map(([key, schema]) => [key, schema ?? {}])),
  }
  const schema = node.kind === 'each' ? { type: 'array', items: entry } : undefined
  const step = compact({
    id: where.key,
    kind: node.kind,
    title: where.title,
    reads: list.path === undefined ? undefined : [list.path],
    tool,
    itemKey: node.itemKey,
    start: node.kind === 'reduce' ? (node.start ?? null) : undefined,
    steps: body.steps,
  })
  return { step, keys: [[where.key, schema]] }
}
