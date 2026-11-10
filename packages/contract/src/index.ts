import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import { Ajv2020, type ErrorObject, type ValidateFunction } from 'ajv/dist/2020.js'
import addFormats from 'ajv-formats'

import type * as T from './types.js'

export type {
  Plan,
  Step,
  DataClass,
  Risk,
  Envelope,
  Budget,
  Money,
  FailureAction,
  Retry,
  AgentManifest,
  Event,
  Actor,
  Entries,
  Route,
  Auth,
  RateLimit,
  Schedule,
  Keys,
  Key,
  Connections,
  Connection,
  ConnectionGrant,
  EnvKey,
  Plain,
  Models,
  Model,
  Price,
} from './types.js'
export type { DriverMetadata, DriverModel } from './driver.js'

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
  entries: load('entries.json'),
  keys: load('keys.json'),
  connections: load('connections.json'),
  models: load('models.json'),
} as const

export const schemaIds = {
  plan: 'https://baori.ai/schema/plan.json',
  agent: 'https://baori.ai/schema/agent.json',
  events: 'https://baori.ai/schema/events.json',
  entries: 'https://baori.ai/schema/entries.json',
  keys: 'https://baori.ai/schema/keys.json',
  connections: 'https://baori.ai/schema/connections.json',
  models: 'https://baori.ai/schema/models.json',
} as const

/**
 * The built-in dev key. It is public on purpose: a guard accepts it in fakes mode only and refuses it in live mode,
 * and runs it starts record actor kind dev. runtime/internal/keys holds an equal copy, kept so by a test.
 */
export const devKey = 'DEV_KEY'

/** The entries format version the build writes and the guard reads. */
export const entriesFormat = 1

/** The connections format version the build writes and the guard reads. */
export const connectionsFormat = 1

/** The models format version the build writes and the guard reads. */
export const modelsFormat = 1

/** The kinds of way in a route can be. */
export const routeKinds = ['http', 'mcp', 'schedule'] as const

/** Data classes a field can carry, in order of sensitivity. */
export const dataClasses = ['public', 'internal', 'personal', 'secret'] as const

/** Risk levels, as in agent.yaml. */
export const riskLevels = ['low', 'medium', 'high'] as const

export { eventTypes } from './event-types.js'

export { customEventNames } from './types.js'
export type { ConditionCheck, CustomEventName } from './types.js'

function compileValidators() {
  const ajv = new Ajv2020({ allErrors: true, strict: false, allowUnionTypes: true })
  addFormats.default(ajv)
  ajv.addKeyword({ keyword: 'dataClass', schemaType: 'string', valid: true })
  const plan = ajv.compile<T.Plan>(schemas.plan)
  return {
    plan,
    agent: ajv.compile<T.AgentManifest>(schemas.agent),
    events: ajv.compile<T.Event>(schemas.events),
    entries: ajv.compile<T.Entries>(schemas.entries),
    keys: ajv.compile<T.Keys>(schemas.keys),
    connections: ajv.compile<T.Connections>(schemas.connections),
    models: ajv.compile<T.Models>(schemas.models),
  }
}

const validators = compileValidators()

export interface Problem {
  path: string
  message: string
}

export type Checked<T> = { ok: true; value: T } | { ok: false; problems: Problem[] }

function toProblem({ instancePath, message = 'invalid' }: ErrorObject): Problem {
  return { path: instancePath || '/', message }
}

function run<T>(fn: ValidateFunction<T>, value: unknown): Checked<T> {
  if (fn(value)) return { ok: true, value }
  return { ok: false, problems: (fn.errors ?? []).map(toProblem) }
}

/** Checks a compiled plan. */
export function checkPlan(value: unknown): Checked<T.Plan> {
  return run(validators.plan, value)
}

/** Checks a parsed agent.yaml. */
export function checkManifest(value: unknown): Checked<T.AgentManifest> {
  return run(validators.agent, value)
}

/** Checks one event from the stream. */
export function checkEvent(value: unknown): Checked<T.Event> {
  return run(validators.events, value)
}

/** Checks a compiled .baori/entries.json. */
export function checkEntries(value: unknown): Checked<T.Entries> {
  return run(validators.entries, value)
}

/** Checks a parsed .baori/keys.json. */
export function checkKeys(value: unknown): Checked<T.Keys> {
  return run(validators.keys, value)
}

/** Checks a compiled .baori/connections.json. */
export function checkConnections(value: unknown): Checked<T.Connections> {
  return run(validators.connections, value)
}

/** Checks a compiled .baori/models.json. */
export function checkModels(value: unknown): Checked<T.Models> {
  return run(validators.models, value)
}

/** Turns problems into one readable message, the way the build prints them. */
export function explain(problems: Problem[]): string {
  return problems.map((p) => `${p.path} ${p.message}`).join('\n')
}

/** Where a walk starts: the dotted path above the plan and the depth of its top steps. */
export interface WalkOptions {
  prefix?: string
  depth?: number
}

/** Walks a plan and returns every step with its dotted path, top to bottom. */
export function walkPlan(
  plan: T.Plan,
  visit: (step: T.Step, path: string, depth: number) => void,
  options: WalkOptions = {},
): void {
  const { prefix = '', depth = 0 } = options
  for (const step of plan.steps) {
    const path = prefix ? `${prefix}.${step.id}` : step.id
    visit(step, path, depth)
    const inner = { prefix: path, depth: depth + 1 }
    if ('steps' in step && Array.isArray(step.steps)) {
      walkPlan({ ...plan, steps: step.steps }, visit, inner)
    }
    if (step.kind === 'agent') {
      walkPlan(step.plan, visit, inner)
    }
    if (step.orUse) {
      walkPlan({ ...plan, steps: [step.orUse] }, visit, inner)
    }
  }
}
