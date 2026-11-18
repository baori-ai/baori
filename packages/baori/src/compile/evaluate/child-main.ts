import { relative } from 'node:path'
import { pathToFileURL } from 'node:url'

import type { Connections, ConnectorTools } from '@baori/contract'

import { moduleFailed, notAnAgent } from '../../errors/declarations.js'
import { setToolTable } from '../../connectors/tool-table.js'
import type { BaoriConfig } from '../../project/define-config.js'
import { loadProject } from '../../project/load-project.js'
import { Agent } from '../../steps/Agent.js'
import { buildPlan } from '../build-plan.js'
import { takeNotices } from '../config/notices.js'
import { serializePlan } from '../emit/serialize.js'
import { evaluate } from './evaluate.js'
import type { Outcome, Problem } from './outcome.js'
import { problemOf } from './purity.js'
import { agentSlots, type Slot } from './slots.js'

/** What the parent asks the child to build: the project, the agent's file, export and name. */
export interface ChildRequest {
  readonly root: string
  readonly file: string
  readonly name: string
  readonly agent: string
  readonly connections: Connections
  /** The config export of baori.config.ts, as data: this child never imports that file. */
  readonly config?: BaoriConfig
  /** The compiled connector tools, which tool('<connection>/<tool>') reads its access and schemas from. */
  readonly tools?: ConnectorTools
}

const SEALED_REFUSALS = new Set(['ERR_ACCESS_DENIED', 'ERR_UNKNOWN_BUILTIN_MODULE'])

const settle = (): Promise<void> => new Promise((resolve) => setImmediate(resolve))

const codeOf = (error: unknown): unknown =>
  typeof error === 'object' && error !== null ? Reflect.get(error, 'code') : undefined

const sealedRefusal = (error: unknown): boolean => SEALED_REFUSALS.has(String(codeOf(error)))

function problemAnswer(error: unknown): string {
  const message = error instanceof Error ? error.message : String(error)
  const code = codeOf(error)
  return JSON.stringify({ problem: typeof code === 'string' ? { code, message } : { message } })
}

/** A flow that cannot be built gives no slots; buildPlan builds it again and says why. */
function slotsOf(agent: Agent): Slot[] {
  try {
    return agentSlots(agent)
  } catch {
    return []
  }
}

async function evaluateAll(agent: Agent): Promise<Map<string, Outcome>> {
  const outcomes = new Map<string, Outcome>()
  const late: Problem[] = []
  const catchLate = (error: unknown): void => {
    late.push(problemOf(error))
  }
  process.on('uncaughtException', catchLate)
  process.on('unhandledRejection', catchLate)
  for (const slot of slotsOf(agent)) {
    late.length = 0
    const outcome = evaluate(slot.fn)
    await settle()
    const [problem] = late
    outcomes.set(slot.ref, problem === undefined ? outcome : { problem })
  }
  process.off('uncaughtException', catchLate)
  process.off('unhandledRejection', catchLate)
  return outcomes
}

async function loadAgent(request: ChildRequest): Promise<Agent> {
  const shown = relative(request.root, request.file)
  const loaded: unknown = await import(pathToFileURL(request.file).href).catch((error: unknown) => {
    throw sealedRefusal(error) ? error : moduleFailed(shown)
  })
  const cls: unknown = Reflect.get(loaded as object, request.name)
  const agent: unknown = typeof cls === 'function' ? Reflect.construct(cls, []) : undefined
  if (!(agent instanceof Agent)) throw notAnAgent(request.name, shown)
  return agent
}

/**
 * The child's work, under the permission model: load the project and the agent, evaluate every
 * slot, build and serialize the plan, and answer it as one JSON line. The calling process never
 * imports the agent file. A sealed refusal while importing it stops the child.
 */
export async function runChild(request: ChildRequest): Promise<string> {
  setToolTable(request.tools)
  const project = await loadProject(request.root, request.connections, request.config)
  const manifest = project.manifest(request.agent)
  const agent = await loadAgent(request).catch((error: unknown) => error)
  if (!(agent instanceof Agent)) {
    if (sealedRefusal(agent)) throw agent
    return problemAnswer(agent)
  }
  const outcomes = await evaluateAll(agent)
  const cls = agent.constructor.name
  const file = relative(request.root, request.file)
  const unit = {
    name: request.agent,
    cls,
    manifest,
    project,
    outcomes,
    prefix: '',
    sub: false,
    file,
  }
  takeNotices()
  try {
    const plan = serializePlan(buildPlan(unit, agent))
    const notices = takeNotices()
    return `${JSON.stringify(notices.length === 0 ? { plan } : { plan, notices })}\n`
  } catch (error) {
    return problemAnswer(error)
  }
}
