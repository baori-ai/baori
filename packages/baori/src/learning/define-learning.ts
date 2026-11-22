import type { Connections, LearningSettings } from '@baori/contract'
import { learningFormat } from '@baori/contract'

import {
  badAgents,
  badSurprising,
  badZone,
  outsideFile,
  surprisingWithoutTuners,
  unknownTicketConnection,
} from './errors.js'

/** What counts as surprising for one agent, tuned only by the roles config/learning.ts names. */
export interface SurprisingSpec {
  readonly anomalyFactor?: number
  readonly signals?: readonly string[]
}

/** What config/learning.ts declares for Momo. */
export interface LearningSpec {
  readonly agents?: 'all' | readonly string[]
  /** The connection tickets go to; left out, the brief is shown on the console to copy or download. */
  readonly tickets?: string
  /** The business zone Momo's Monday 09:00 run is read in, such as Europe/Amsterdam; UTC when left out. */
  readonly zone?: string
  readonly tuners?: readonly string[]
  readonly surprising?: Readonly<Record<string, SurprisingSpec>>
}

const recorded: unknown[] = []

/** Declares Momo's settings in config/learning.ts. */
export function defineLearning<const T extends LearningSpec>(spec: T): T {
  recorded.push(spec)
  return spec
}

/** The learning settings a config file declared, the last one kept, none when it declared none. */
export function takeLearning(file: string): unknown {
  const declared = recorded.splice(0).at(-1)
  if (declared !== undefined && !file.replaceAll('\\', '/').endsWith('config/learning.ts')) {
    throw outsideFile(file)
  }
  return declared
}

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const AGENT = /^[a-z][a-z0-9-]*$/u
const SIGNALS: readonly string[] = [
  'failure',
  'hand-over',
  'fallback',
  'approver-changed',
  'failed-check',
  'cost-anomaly',
  'speed-anomaly',
  'out-of-scope',
  'teach',
]

function agentsOf(declared: unknown): LearningSettings['agents'] {
  if (declared === undefined || declared === 'all') return 'all'
  if (!Array.isArray(declared)) throw badAgents('is not a list')
  const listed: unknown[] = declared
  const stray = listed.find((one) => typeof one !== 'string' || !AGENT.test(one))
  if (stray !== undefined) {
    throw badAgents(
      `names ${JSON.stringify(stray)}, which is not an agent name in lower case letters and hyphens`,
    )
  }
  return [...new Set(declared as string[])].sort()
}

type Surprising = NonNullable<LearningSettings['surprising']>
type Signal = NonNullable<Surprising[string]['signals']>[number]

const isSignal = (value: unknown): value is Signal =>
  typeof value === 'string' && SIGNALS.includes(value)

function factorOf(agent: string, factor: unknown): number | undefined {
  if (factor === undefined) return undefined
  if (typeof factor !== 'number' || factor <= 1) {
    throw badSurprising(agent, 'needs an anomalyFactor above 1, or none')
  }
  return factor
}

function signalsOf(agent: string, signals: unknown): Signal[] | undefined {
  if (signals === undefined) return undefined
  const named: unknown[] = Array.isArray(signals) ? (signals as unknown[]) : [signals]
  const unknown = named.find((one) => !isSignal(one))
  if (!Array.isArray(signals) || unknown !== undefined) {
    throw badSurprising(
      agent,
      `names the signal ${JSON.stringify(unknown ?? signals)}, which is not one of ${SIGNALS.join(', ')}`,
    )
  }
  return [...new Set(named.filter(isSignal))]
}

function oneSurprising(agent: string, setting: unknown): Surprising[string] {
  if (!AGENT.test(agent)) throw badSurprising(agent, 'is not an agent name')
  const one = isRecord(setting) ? setting : {}
  const anomalyFactor = factorOf(agent, one.anomalyFactor)
  const signals = signalsOf(agent, one.signals)
  return {
    ...(anomalyFactor !== undefined && { anomalyFactor }),
    ...(signals !== undefined && { signals }),
  }
}

function surprisingOf(declared: unknown, tuners: readonly string[]): Surprising | undefined {
  if (!isRecord(declared) || Object.keys(declared).length === 0) return undefined
  if (tuners.length === 0) throw surprisingWithoutTuners(Object.keys(declared).sort())
  return Object.fromEntries(
    Object.entries(declared)
      .sort(([a], [b]) => a.localeCompare(b))
      .map(([agent, setting]) => [agent, oneSurprising(agent, setting)]),
  )
}

function zoneOf(zone: unknown): string {
  if (zone === undefined) return 'UTC'
  const named = typeof zone === 'string' ? zone : JSON.stringify(zone)
  try {
    new Intl.DateTimeFormat('en', { timeZone: named }).format(0)
    return named
  } catch {
    throw badZone(named)
  }
}

/**
 * Compiles config/learning.ts to .baori/learning.json: the agents Momo learns from, where tickets go (a
 * connection config/connections.ts holds, or the console), the business zone of its Monday 09:00 run, the
 * roles that may tune what is surprising and, only when such roles are named, the per-agent surprising
 * settings. The budget share is never set here: it is 10 percent at most, always.
 */
export function compileLearning(declared: unknown, connections: Connections): LearningSettings {
  const spec = (isRecord(declared) ? declared : {}) as LearningSpec
  const names = Object.keys(connections.connections).sort()
  if (spec.tickets !== undefined && !names.includes(spec.tickets)) {
    throw unknownTicketConnection(spec.tickets, names)
  }
  const tuners = [...new Set(spec.tuners ?? [])].sort()
  const surprising = surprisingOf(spec.surprising, tuners)
  return {
    format: learningFormat,
    agents: agentsOf(spec.agents),
    schedule: { day: 'monday', hour: 9, zone: zoneOf(spec.zone) },
    budgetShare: 0.1,
    anomalyFactor: 2,
    weeks: 4,
    fleetTop: 5,
    tickets: spec.tickets ?? null,
    tuners,
    ...(surprising !== undefined && { surprising }),
  }
}
