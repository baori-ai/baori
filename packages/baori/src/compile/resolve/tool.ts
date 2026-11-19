import { accessNarrowed, undeclared, writeWithoutAccess } from '../../errors/declarations.js'
import { connectorGrantAccess, connectorNotGranted } from '../../errors/connectors/grants.js'
import { checkBackNotSlow, checkBackTooShort } from '../../errors/connectors/check-back.js'
import { withinNotSlow } from '../../errors/flow.js'
import { uniqueField } from '../../errors/wiring.js'
import { kebabCase } from '../../names.js'
import { connectorToolName } from '../../steps/connector-tool.js'
import type { Tool } from '../../steps/Tool.js'
import { deadlinesOf } from '../config/deadlines.js'
import { convertSchema } from '../convert-schema.js'
import { compact, type Fields } from '../scope.js'
import type { Line } from '../unit.js'
import type { Wiring } from '../wire.js'
import { common, conditionOf, declared, wiringOf, type Request, type Resolved } from './request.js'
import { narrowerRisk, transportOf, type ToolDeclaration } from './transport.js'

/** The framework defaults of a read tool: three tries, backoff 1 then 5 seconds, 10s timeout. */
const readRetry = { tries: 3, backoff: [1, 5], timeout: '10s' } as const

/** A connector tool takes its access from the build: a grant line can neither widen nor narrow it. */
function connectorDeclaration(request: Request, tool: Tool, name: string): ToolDeclaration {
  const who = declared(request, name)
  const used = { name, connection: name.split('/')[0] ?? '', access: tool.access }
  const entry = request.unit.manifest.tools?.[name]
  if (entry === undefined) throw connectorNotGranted(who, used)
  const declaration: ToolDeclaration = typeof entry === 'string' ? { access: entry } : entry
  if (declaration.access !== tool.access) throw connectorGrantAccess(who, used)
  return declaration
}

function declarationOf(request: Request, tool: Tool, name: string): ToolDeclaration {
  if (connectorToolName(tool.constructor) !== undefined) {
    return connectorDeclaration(request, tool, name)
  }
  const who = declared(request, tool.constructor.name)
  const entry = request.unit.manifest.tools?.[name]
  if (entry === undefined) throw undeclared(who, { name, section: 'tools' })
  const declaration: ToolDeclaration = typeof entry === 'string' ? { access: entry } : entry
  if (declaration.access === 'write' && tool.access !== 'write') {
    throw writeWithoutAccess(who, name)
  }
  if (tool.access === 'write' && declaration.access === 'read') throw accessNarrowed(who, name)
  return declaration
}

function retryOf(access: string, tool: Tool, tries: number | undefined): Fields | undefined {
  const count = tries ?? tool.tries
  if (access === 'write') return count === undefined ? undefined : { tries: count }
  return {
    tries: count ?? readRetry.tries,
    backoff: tool.backoff ?? readRetry.backoff,
    timeout: tool.timeout ?? readRetry.timeout,
  }
}

function uniqueOf(line: Line, names: readonly string[], wiring: Wiring): string[] {
  return names.map((field) => {
    const path = wiring.fields[field]
    if (path === undefined) throw uniqueField({ where: line.where, field })
    return path
  })
}

const MINUTE_MS = 60_000

const UNIT_MS: Readonly<Record<string, number>> = {
  ms: 1,
  s: 1000,
  m: 60_000,
  h: 3_600_000,
  d: 86_400_000,
  w: 604_800_000,
}

/** A check-back of at least one minute, refused at build when shorter or no duration (Q-B9-b). */
function checkBackOf(request: Request, tool: Tool): Fields {
  const value = tool.checkBack
  if (value === undefined) return {}
  if (!tool.slow) throw checkBackNotSlow(request.line.where)
  const found = /^(\d+)(ms|s|m|h|d|w)$/u.exec(value)
  const ms = found === null ? 0 : Number(found[1]) * (UNIT_MS[found[2] ?? ''] ?? 0)
  if (ms < MINUTE_MS) throw checkBackTooShort(request.line.where, value)
  return { checkBack: value }
}

/** A slow tool's mark and ticket deadline, deadlines.slowTool when its line says none; a within on a quick tool's line is refused. */
function slowOf(request: Request, tool: Tool, inherited: Wiring | undefined): Fields {
  const { line, unit } = request
  const within = inherited === undefined ? line.node.within : undefined
  const checkBack = checkBackOf(request, tool)
  if (!tool.slow) {
    if (within !== undefined) throw withinNotSlow(line.where)
    return {}
  }
  return {
    slow: true,
    deadline: within?.code ?? deadlinesOf(unit.project.config).slowTool,
    ...checkBack,
  }
}

/** Resolves a tool line; a fallback passes the wiring of the line it stands in for. */
export function resolveTool(request: Request, tool: Tool, inherited?: Wiring): Resolved {
  const { unit, line } = request
  const cls = tool.constructor.name
  const name = connectorToolName(tool.constructor) ?? kebabCase(cls)
  const declaration = declarationOf(request, tool, name)
  const input = convertSchema(tool.input, { cls, property: 'input' }, 'input')
  const output = convertSchema(tool.output, { cls, property: 'output' }, 'output')
  const wiring = inherited ?? wiringOf(request, input)
  const who = declared(request, cls)
  const transport = transportOf(unit.project, unit.manifest, { tool, name, declaration, who })
  const unique = tool.unique.length > 0 ? tool.unique : (declaration.unique ?? [])
  const step = compact({
    ...common(line),
    kind: 'tool',
    tool: name,
    ...transport,
    access: declaration.access,
    risk: narrowerRisk(tool.risk, declaration.risk),
    condition: inherited === undefined ? conditionOf(request, 'when') : undefined,
    reads: wiring.reads,
    retry: retryOf(declaration.access, tool, inherited === undefined ? line.node.tries : undefined),
    input,
    output,
    unique: uniqueOf(line, unique, wiring),
    idempotency: declaration.idempotency,
    reconcile: declaration.reconcile ?? (tool.reconcile === undefined ? undefined : true),
    approval: declaration.approval,
    ...slowOf(request, tool, inherited),
  })
  return { step, keys: [[line.where.key, output]], wiring }
}
