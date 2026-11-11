import type { Connection } from '@baori/contract'

import { pinFile } from './mcp/pin-file.js'
import type { PinState } from './mcp/pin-state.js'

/** What doctor says of a connector connection: what is missing, a note when ready, and the next action. */
export interface ConnectorGap {
  readonly missing: readonly string[]
  readonly fix: string | null
  readonly note?: string
}

const keysOf = (connection: Connection): string =>
  [...new Set(connection.env.map(({ key }) => key))].join(' and ')

function pinGap(name: string, connection: Connection, state: PinState): ConnectorGap {
  const keys = keysOf(connection)
  const set = keys === '' ? '' : ` with ${keys} set`
  if (state === 'none') {
    return {
      missing: ['not pinned yet'],
      fix: `Run baori build${set} to pin its tool list, then commit ${pinFile(name)}.`,
    }
  }
  if (state === 'changed') {
    return {
      missing: ['its server lists other tools than the pinned list'],
      fix: `Read the change with baori build, then run baori connections:accept ${name}.`,
    }
  }
  if (state === 'matching') return { missing: [], fix: null, note: 'pinned and matching' }
  return {
    missing: [],
    note: 'pinned, its server not checked',
    fix: `Run baori build${set} to check the pinned list against the server.`,
  }
}

/** What is known of a connection's kind: the pin states, and whether its tools come from an API description. */
export interface Known {
  readonly pins: ReadonlyMap<string, PinState> | undefined
  readonly described: boolean
}

/**
 * The state of a connection whose tools come from a pinned list or an API description, once its
 * keys are set: an mcp connection by its pin, and any other by the one fact that live HTTP calls
 * are not built yet. Nothing for a connection of another kind.
 */
export function connectorGap(
  name: string,
  connection: Connection,
  known: Known,
): ConnectorGap | undefined {
  const { pins } = known
  if (connection.driver === 'mcp') {
    return pins === undefined ? undefined : pinGap(name, connection, pins.get(name) ?? 'none')
  }
  if (!known.described) return undefined
  return {
    missing: ['live HTTP calls are not built yet'],
    fix: `Play ${name} on fakes with baori dev. Live HTTP calls come in a later version.`,
  }
}
