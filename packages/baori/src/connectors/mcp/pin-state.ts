import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

import type { Connections } from '@baori/contract'

import { writeWhole } from '../../cli/build/write-whole.js'
import { digestOf } from '../tool-hash.js'
import { pinPath } from './pin-file.js'

/** How the pinned list of an mcp connection stood at the last build that looked. */
export type PinState = 'none' | 'unchecked' | 'matching' | 'changed'

/** What the last builds found, beside the plans folder. It is not committed and holds no key. */
export const pinStateFile = '.baori/pin-state.json'

interface Noted {
  readonly state: PinState
  /** The digest of the pinned file the state was found for. */
  readonly pin: string
}

type Notes = Readonly<Record<string, Noted>>

function notesOf(root: string): Notes {
  try {
    const notes: unknown = JSON.parse(readFileSync(join(root, pinStateFile), 'utf8'))
    return typeof notes === 'object' && notes !== null ? (notes as Notes) : {}
  } catch {
    return {}
  }
}

function pinDigest(root: string, connection: string): string | undefined {
  const path = pinPath(root, connection)
  return existsSync(path) ? digestOf(readFileSync(path, 'utf8')) : undefined
}

/** Keeps what a build found for one connection: its server matched the pin, differed, or was not asked. */
export function notePin(root: string, connection: string, state: PinState): void {
  const pin = pinDigest(root, connection)
  if (pin === undefined) return
  const notes = { ...notesOf(root), [connection]: { state, pin } }
  writeWhole(join(root, pinStateFile), `${JSON.stringify(notes, null, 2)}\n`)
}

/**
 * How the pin of one connection stands, with no server asked: none when it has no pinned file, and
 * unchecked when no build has compared this very file with the server.
 */
export function pinStateOf(root: string, connection: string): PinState {
  const pin = pinDigest(root, connection)
  if (pin === undefined) return 'none'
  const noted = notesOf(root)[connection]
  return noted?.pin === pin && noted.state !== 'none' ? noted.state : 'unchecked'
}

/** The pin state of every mcp connection, by name. */
export function pinStates(root: string, connections: Connections): Map<string, PinState> {
  const names = Object.entries(connections.connections)
    .filter(([, { driver }]) => driver === 'mcp')
    .map(([name]) => name)
  return new Map(names.map((name) => [name, pinStateOf(root, name)]))
}
