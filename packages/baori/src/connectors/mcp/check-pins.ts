import type { Connections, PinnedTools } from '@baori/contract'

import { environmentKeys, type Environment } from '../../config.js'
import { mcpNoKey, pinChanged } from '../../errors/connectors/mcp.js'
import { diffLines, diffPins, type Marks, type PinChange } from './pin-diff.js'
import { pinFile, pinOf, readPin, writePin, type Listing } from './pin-file.js'
import { notePin } from './pin-state.js'
import { keysOf } from './reach.js'

/** One check of the pins of a project: where it is, what it may say, and how it reaches a server. */
export interface PinRun {
  readonly root: string
  readonly connections: Connections
  readonly environment: Environment
  readonly marks: (connection: string) => Marks
  readonly say: (line: string) => void
  readonly warn: (line: string) => void
  /** Fetches a server's tool list. Absent in a build that never contacts a server, like baori dev. */
  readonly list?: (connection: string) => Promise<Listing>
  /** The tools a connection's package marks read, for a connection backed by a package's MCP server. */
  readonly readOf?: (connection: string) => readonly string[] | undefined
}

/** The mcp connections of a project, sorted by name. */
export function mcpConnections(connections: Connections): string[] {
  return Object.entries(connections.connections)
    .filter(([, { driver }]) => driver === 'mcp')
    .map(([name]) => name)
    .sort()
}

/** The env keys of a connection that hold no value. */
function unsetKeys(run: PinRun, connection: string): string[] {
  const set = environmentKeys(run.root, run.environment)
  return keysOf(run.connections, connection).filter((key) => !set.has(key))
}

/** The committed pin and what the server lists now, with every difference between the two. */
export interface Compared {
  readonly pinned: PinnedTools | undefined
  readonly fetched: PinnedTools
  readonly changes: readonly PinChange[]
}

/** Fetches the list of one connection and compares it with its pin. It writes nothing. */
export async function comparePin(
  run: PinRun & { readonly list: NonNullable<PinRun['list']> },
  connection: string,
): Promise<Compared> {
  const pinned = readPin(run.root, connection)
  const read = run.readOf?.(connection)
  const listed = pinOf(connection, await run.list(connection))
  const fetched = read === undefined ? listed : { ...listed, read: [...read].sort() }
  return { pinned, fetched, changes: pinned === undefined ? [] : diffPins(pinned, fetched) }
}

/** Prints a diff as lines a person judges, through the given writer. */
export function showChanges(run: PinRun, connection: string, changes: readonly PinChange[]): void {
  for (const line of diffLines(connection, changes, run.marks(connection))) run.warn(line)
}

function unchecked(run: PinRun, connection: string, missing: readonly string[]): PinnedTools {
  const pin = readPin(run.root, connection)
  if (pin === undefined) {
    throw mcpNoKey(connection, keysOf(run.connections, connection), pinFile(connection))
  }
  if (run.list === undefined) return pin
  notePin(run.root, connection, 'unchecked')
  run.say(
    `${connection}: built from ${pinFile(connection)}. Its server was not checked, because ` +
      `${missing.join(' and ')} is not set.`,
  )
  return pin
}

async function checkOne(run: PinRun, connection: string): Promise<PinnedTools> {
  const missing = unsetKeys(run, connection)
  const { list } = run
  if (list === undefined || missing.length > 0) return unchecked(run, connection, missing)
  const { pinned, fetched, changes } = await comparePin({ ...run, list }, connection)
  if (pinned === undefined) {
    const file = writePin(run.root, fetched)
    run.say(
      `${connection}: pinned ${String(fetched.tools.length)} tools in ${file}. Every tool is ` +
        'write until config/connections.ts marks it read. Commit the file.',
    )
    notePin(run.root, connection, 'matching')
    return fetched
  }
  notePin(run.root, connection, changes.length === 0 ? 'matching' : 'changed')
  if (changes.length === 0) return pinned
  showChanges(run, connection, changes)
  throw pinChanged(connection, changes.length)
}

/**
 * The pin of every mcp connection, by connection. With the key set the server is asked and any
 * difference stops the build; with a pin and no key the committed pin is used and the build says
 * the server was not checked; with neither the build stops. A first list is pinned at once.
 */
export async function checkPins(run: PinRun): Promise<Map<string, PinnedTools>> {
  const pins = new Map<string, PinnedTools>()
  for (const connection of mcpConnections(run.connections)) {
    pins.set(connection, await checkOne(run, connection))
  }
  return pins
}
