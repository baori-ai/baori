import type { BrainSettings, Connections } from '@baori/contract'
import {
  brainFormat,
  brainGroups as groupList,
  defaultStuckDays,
  type brainGroups,
} from '@baori/contract'

import { brainOutsideFile, noStates, unknownGroup, unknownInputConnection } from './errors.js'

const BRAIN_FILE = 'config/brain.ts'

/** One of the eight groups a kind of thing sits under. */
export type Group = (typeof brainGroups)[number]

/** One kind of thing: its group, its states, the keys that match it, its personal keys and its stuck age. */
export interface KindSpec {
  readonly group: Group
  readonly states: readonly string[]
  readonly match?: readonly string[]
  readonly personal?: readonly string[]
  readonly stuckDays?: number
}

/** A connection whose events the Brain files as happenings, under a tool name. */
export interface InputSpec {
  readonly connection: string
  readonly events: readonly string[]
  readonly tool: string
}

/** What config/brain.ts declares. A record's kind is its specific type; its group is one of the eight. */
export interface BrainSpec {
  readonly kinds: Readonly<Record<string, KindSpec>>
  readonly inputs?: readonly InputSpec[]
  readonly floors?: readonly string[]
}

const recorded: unknown[] = []

/** Declares the Brain's kinds of thing, inputs and floors in config/brain.ts. */
export function defineBrain<const T extends BrainSpec>(spec: T): T {
  recorded.push(spec)
  return spec
}

/** The Brain settings a config file declared, the last one kept, none when it declared none. */
export function takeBrain(file: string): unknown {
  const declared = recorded.splice(0).at(-1)
  if (declared !== undefined && file !== BRAIN_FILE) throw brainOutsideFile(file)
  return declared
}

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

function refuseUnlessWhole(spec: BrainSpec, connections: Connections): void {
  for (const [name, kind] of Object.entries(spec.kinds)) {
    if (!(groupList as readonly string[]).includes(kind.group))
      throw unknownGroup(name, kind.group, groupList)
    if (kind.states.length === 0) throw noStates(name)
  }
  const known = Object.keys(connections.connections)
  for (const input of spec.inputs ?? [])
    if (!known.includes(input.connection)) throw unknownInputConnection(input.connection, known)
}

/**
 * Compiles config/brain.ts to .baori/brain.json: each declared kind with its stuck age, 7 days by
 * default, and the declared inputs and floors. A kind under no group, a kind with no states and an
 * input on an unknown connection are refused.
 */
export function compileBrain(declared: unknown, connections: Connections): BrainSettings {
  const spec = (isRecord(declared) ? declared : { kinds: {} }) as unknown as BrainSpec
  refuseUnlessWhole(spec, connections)
  const kinds = Object.fromEntries(
    Object.entries(spec.kinds).map(([name, kind]) => [
      name,
      {
        group: kind.group,
        states: [...kind.states] as [string, ...string[]],
        ...(kind.match && { match: [...kind.match] }),
        ...(kind.personal && { personal: [...kind.personal] }),
        stuckDays: kind.stuckDays ?? defaultStuckDays,
      },
    ]),
  )
  return {
    format: brainFormat,
    kinds,
    inputs: (spec.inputs ?? []).map((input) => ({
      ...input,
      events: [...input.events] as [string, ...string[]],
    })),
    floors: [...(spec.floors ?? [])],
  }
}
