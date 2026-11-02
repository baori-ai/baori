/**
 * @baori/contract
 *
 * The three documents everything in Baori meets at:
 *   - the plan (what the runtime runs, what the living view draws)
 *   - agent.yaml (what the agent is and may do)
 *   - the event stream (what a run tells the world, in the AG-UI format)
 *
 * This package holds the JSON Schemas, the TypeScript types generated from
 * them, and validators. It has no other dependencies on purpose: a package
 * that wants to plug into Baori depends on this and nothing else.
 */
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { Ajv2020, type ErrorObject, type ValidateFunction } from 'ajv/dist/2020.js'
import addFormats from 'ajv-formats'

export type { Plan, Step, DataClass, Risk, Envelope, Budget, Money, FailureAction, Retry } from './types.js'
export type { AgentManifest } from './types.js'
export type { Event } from './types.js'

const here = dirname(fileURLToPath(import.meta.url))
const schemaDir = join(here, '..', 'schema')

function load(name: string): Record<string, unknown> {
  return JSON.parse(readFileSync(join(schemaDir, name), 'utf8')) as Record<string, unknown>
}

/** The raw JSON Schemas, for editors, docs and other languages. */
export const schemas = {
  plan: load('plan.json'),
  agent: load('agent.json'),
  events: load('events.json'),
} as const

export const schemaIds = {
  plan: 'https://baori.ai/schema/plan.json',
  agent: 'https://baori.ai/schema/agent.json',
  events: 'https://baori.ai/schema/events.json',
} as const

/** Data classes a field can carry, in order of sensitivity. */
export const dataClasses = ['public', 'internal', 'personal', 'secret'] as const

/** Risk levels, as in agent.yaml. */
export const riskLevels = ['low', 'medium', 'high'] as const

/** The AG-UI event names Baori emits, plus the names of its own CUSTOM events. */
export const eventTypes = [
  'RUN_STARTED',
  'RUN_FINISHED',
  'RUN_ERROR',
  'STEP_STARTED',
  'STEP_FINISHED',
  'TOOL_CALL_START',
  'TOOL_CALL_ARGS',
  'TOOL_CALL_END',
  'TOOL_CALL_RESULT',
  'TEXT_MESSAGE_START',
  'TEXT_MESSAGE_CONTENT',
  'TEXT_MESSAGE_END',
  'STATE_SNAPSHOT',
  'CUSTOM',
] as const

export const customEventNames = [
  'approval.requested',
  'approval.reminded',
  'approval.escalated',
  'approval.answered',
  'gate.stopped',
  'cost.updated',
  'budget.stopped',
  'data.flow',
  'guard.blocked',
  'notify.sent',
  'agent.started',
  'agent.finished',
] as const

let ajv: Ajv2020 | undefined

function compiler(): Ajv2020 {
  if (ajv) return ajv
  ajv = new Ajv2020({ allErrors: true, strict: false, allowUnionTypes: true })
  addFormats.default ? addFormats.default(ajv) : (addFormats as unknown as (a: Ajv2020) => void)(ajv)
  // dataClass is Baori's own keyword on schema properties; the guard and the view read it.
  ajv.addKeyword({ keyword: 'dataClass', schemaType: 'string', valid: true })
  ajv.addSchema(schemas.plan, schemaIds.plan)
  ajv.addSchema(schemas.agent, schemaIds.agent)
  ajv.addSchema(schemas.events, schemaIds.events)
  return ajv
}

export type Problem = { path: string; message: string }

export type Checked<T> = { ok: true; value: T } | { ok: false; problems: Problem[] }

function run<T>(fn: ValidateFunction, value: unknown): Checked<T> {
  if (fn(value)) return { ok: true, value: value as T }
  const problems = (fn.errors ?? []).map((e: ErrorObject) => ({
    path: e.instancePath || '/',
    message: e.message ?? 'invalid',
  }))
  return { ok: false, problems }
}

/** Checks a compiled plan. */
export function checkPlan(value: unknown): Checked<import('./types.js').Plan> {
  return run(compiler().getSchema(schemaIds.plan)!, value)
}

/** Checks a parsed agent.yaml. */
export function checkManifest(value: unknown): Checked<import('./types.js').AgentManifest> {
  return run(compiler().getSchema(schemaIds.agent)!, value)
}

/** Checks one event from the stream. */
export function checkEvent(value: unknown): Checked<import('./types.js').Event> {
  return run(compiler().getSchema(schemaIds.events)!, value)
}

/** Turns problems into one readable message, the way the build prints them. */
export function explain(problems: Problem[]): string {
  return problems.map((p) => `${p.path} ${p.message}`).join('\n')
}

/** Walks a plan and returns every step with its dotted path, top to bottom. */
export function walkPlan(
  plan: import('./types.js').Plan,
  visit: (step: import('./types.js').Step, path: string, depth: number) => void,
  prefix = '',
  depth = 0,
): void {
  for (const step of plan.steps) {
    const path = prefix ? `${prefix}.${step.id}` : step.id
    visit(step, path, depth)
    if ('steps' in step && Array.isArray(step.steps)) {
      walkPlan({ ...plan, steps: step.steps }, visit, path, depth + 1)
    }
    if (step.kind === 'agent') {
      walkPlan(step.plan, visit, path, depth + 1)
    }
    if (step.orUse) {
      walkPlan({ ...plan, steps: [step.orUse] }, visit, path, depth + 1)
    }
  }
}
