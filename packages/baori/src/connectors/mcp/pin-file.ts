import { existsSync, mkdirSync, readFileSync } from 'node:fs'
import { join, resolve, sep } from 'node:path'

import { checkPinned, pinnedFormat, type PinnedTool, type PinnedTools } from '@baori/contract'

import { writeWhole } from '../../cli/build/write-whole.js'
import { badPinName, pinEdited, pinUnreadable } from '../../errors/connectors/pins.js'
import { toolHash } from '../tool-hash.js'
import { toolNameOf, toolNames } from '../tool-name.js'

/** The committed folder of pinned tool lists and recorded answers, inside the project. */
export const pinnedFolder = '.baori/pinned'

const CONNECTION = /^[a-z][a-z0-9-]*$/u

/** One tool as the guard's `mcp list` prints it. */
export interface ListedTool {
  readonly name: string
  readonly description?: string
  readonly inputSchema: object
  readonly outputSchema?: object
}

/** A server's tool list as the guard's `mcp list` prints it. */
export interface Listing {
  readonly protocol: string
  readonly tools: readonly ListedTool[]
}

/** The pinned file of a connection, as the project-relative path a person reads. */
export function pinFile(connection: string): string {
  if (!CONNECTION.test(connection)) throw badPinName(connection)
  return `${pinnedFolder}/${connection}.json`
}

/** The pinned file of a connection on disk. It is built from a checked name and stays in the folder. */
export function pinPath(root: string, connection: string): string {
  const folder = resolve(root, pinnedFolder)
  const path = resolve(root, pinFile(connection))
  if (!path.startsWith(`${folder}${sep}`)) throw badPinName(connection)
  return path
}

/** The pin a server's list gives: each tool with its kebab name and its hash, sorted by tool. */
export function pinOf(connection: string, listing: Listing): PinnedTools {
  toolNames(
    connection,
    listing.tools.map((tool) => tool.name),
  )
  const tools = listing.tools.map((listed): PinnedTool => {
    const { name, description = '', inputSchema, outputSchema } = listed
    const output = outputSchema === undefined ? {} : { output: outputSchema }
    const hashed = { name, description, input: inputSchema, ...output }
    return { ...hashed, tool: toolNameOf(connection, name), hash: toolHash(hashed) } as PinnedTool
  })
  tools.sort((a, b) => (a.tool < b.tool ? -1 : Number(a.tool > b.tool)))
  return { format: pinnedFormat, connection, protocol: listing.protocol, tools }
}

/** The bytes of a pinned file: the same pin always gives the same text. */
export function pinText(pin: PinnedTools): string {
  return `${JSON.stringify(pin, null, 2)}\n`
}

function checkedPin(path: string, connection: string): PinnedTools | undefined {
  try {
    const checked = checkPinned(JSON.parse(readFileSync(path, 'utf8')))
    return checked.ok && checked.value.connection === connection ? checked.value : undefined
  } catch {
    return undefined
  }
}

function editedTool(pin: PinnedTools): PinnedTool | undefined {
  return pin.tools.find(({ name, description, input, output, hash }) => {
    const shaped = output === undefined ? {} : { output }
    return toolHash({ name, description, input, ...shaped }) !== hash
  })
}

/**
 * The committed pin of a connection, or nothing when it has none yet. A tool whose stored hash is
 * not the hash of its own name, description and schemas stops the read, so the hash always covers
 * what the file holds.
 */
export function readPin(root: string, connection: string): PinnedTools | undefined {
  const path = pinPath(root, connection)
  if (!existsSync(path)) return undefined
  const pin = checkedPin(path, connection)
  if (pin === undefined) throw pinUnreadable(connection, pinFile(connection))
  const edited = editedTool(pin)
  if (edited !== undefined) throw pinEdited(connection, pinFile(connection), edited.tool)
  return pin
}

/** Writes a pin whole or not at all, and gives the file a person commits. */
export function writePin(root: string, pin: PinnedTools): string {
  const path = pinPath(root, pin.connection)
  mkdirSync(join(root, pinnedFolder), { recursive: true })
  writeWhole(path, pinText(pin))
  return pinFile(pin.connection)
}
