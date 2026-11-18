import { schemas } from './schemas.js'
import { run, validator, type Checked, type Problem } from './validate.js'
import type * as T from './types.js'

export type { Checked, Problem } from './validate.js'
export * from './connectors.js'
export * from './stores.js'
export * from './controls/controls.js'
export { schemas, schemaIds } from './schemas.js'
export { checkValue } from './check-value.js'
export {
  outsideSchemaRefusal,
  OUTSIDE_SCHEMA_MAX_BYTES,
  OUTSIDE_SCHEMA_MAX_DEPTH,
  withoutUnsafePatterns,
  type OutsideLimit,
  type OutsideRefusal,
  type UnsafePatterns,
} from './outside-schema.js'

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
  RouteSigning,
  RouteEvents,
  ConnectionEvents,
  EventShape,
  DeliveryId,
  Schedule,
  Keys,
  Key,
  Connections,
  Connection,
  ConnectionSigning,
  ConnectionGrant,
  EnvKey,
  Plain,
  Models,
  Model,
  Price,
  Approvers,
  StoreChoice,
  SignInConfig,
  Person,
} from './types.js'
export type {
  DriverMetadata,
  DriverModel,
  EmbeddingModel,
  StorageAbilities,
  StorageDriverMetadata,
} from './driver.js'

/**
 * The built-in dev key. It is public on purpose: a guard accepts it in fakes mode only and refuses it in live mode,
 * and runs it starts record actor kind dev. runtime/internal/keys holds an equal copy, kept so by a test.
 */
export const devKey = 'DEV_KEY'

/** The entries format version the build writes and the guard reads. */
export const entriesFormat = 1

/** The connections format version the build writes and the guard reads. */
export const connectionsFormat = 1

/** The approvers format version the build writes and the guard reads. */
export const approversFormat = 1

/** The store choice format version the build writes and the guard reads. */
export const storeFormat = 1

/** The sign-in format version the build writes and the guard reads. */
export const signInFormat = 1

/** The models format version the build writes and the guard reads. */
export const modelsFormat = 1

/** The kinds of way in a route can be. */
export const routeKinds = ['http', 'mcp', 'schedule', 'sync', 'webhook'] as const

/** Data classes a field can carry, in order of sensitivity. */
export const dataClasses = ['public', 'internal', 'personal', 'secret'] as const

/** Risk levels, as in agent.yaml. */
export const riskLevels = ['low', 'medium', 'high'] as const

export { eventTypes } from './event-types.js'

export { customEventNames } from './types.js'
export type { ConditionCheck, CustomEventName } from './types.js'

function compileValidators() {
  return {
    plan: validator<T.Plan>(schemas.plan),
    agent: validator<T.AgentManifest>(schemas.agent),
    events: validator<T.Event>(schemas.events),
    entries: validator<T.Entries>(schemas.entries),
    keys: validator<T.Keys>(schemas.keys),
    connections: validator<T.Connections>(schemas.connections),
    models: validator<T.Models>(schemas.models),
    approvers: validator<T.Approvers>(schemas.approvers),
    store: validator<T.StoreChoice>(schemas.store),
    signIn: validator<T.SignInConfig>(schemas.signIn),
  }
}

const validators = compileValidators()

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

/** Checks a compiled .baori/approvers.json. */
export function checkApprovers(value: unknown): Checked<T.Approvers> {
  return run(validators.approvers, value)
}

/** Checks a compiled .baori/signin.json. */
export function checkSignIn(value: unknown): Checked<T.SignInConfig> {
  return run(validators.signIn, value)
}

/** Checks a compiled .baori/store.json. */
export function checkStore(value: unknown): Checked<T.StoreChoice> {
  return run(validators.store, value)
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
