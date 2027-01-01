/**
 * baori risk and baori trust-card (I29). Each reads the release facts file named by --facts and runs only when its
 * flag is on. baori trust-card first prints the names preview, each ticked, on standard error; --untick <name> unticks
 * one, and --make then prints the SVG image to standard output to download. Nothing is written to disk and no host is called.
 */
import { readFile } from 'node:fs/promises'
import { resolve } from 'node:path'

import type { Io } from '../cli/io.js'
import { flagOn, NORTHSTAR_FLAGS, readFacts, type ReleaseFacts } from './facts.js'
import { riskSentence } from './risk.js'
import { makeTrustCard, previewNames, untick } from './trust-card.js'

/** The flags of the two commands. */
export interface NorthstarFlags {
  readonly facts?: string | undefined
  readonly untick: readonly string[]
  readonly make: boolean
}

/** What the commands need from outside: the environment the flags are read from. */
export interface NorthstarSeams {
  readonly env: (name: string) => string | undefined
}

/** Reads --facts, each --untick and --make. */
export function northstarFlagsOf(rest: readonly string[]): NorthstarFlags {
  const valueAfter = (index: number): string | undefined => rest[index + 1]
  const unticked = rest.flatMap((arg, index) =>
    arg === '--untick' ? [valueAfter(index) ?? ''] : [],
  )
  const at = rest.indexOf('--facts')
  return {
    facts: at === -1 ? undefined : valueAfter(at),
    untick: unticked,
    make: rest.includes('--make'),
  }
}

/** The JSON of the facts file, or one sentence that names the file as the person typed it and what is wrong. */
async function jsonOf(file: string, io: Io): Promise<unknown> {
  const again = 'then run the command again.'
  const raw = await readFile(resolve(io.cwd, file), 'utf8').catch(() => {
    throw new Error(
      `The release facts file ${file} cannot be read. Check the path after --facts, ${again}`,
    )
  })
  try {
    return JSON.parse(raw) as unknown
  } catch {
    throw new Error(
      `The release facts file ${file} is not valid JSON. Write it as one JSON object, ${again}`,
    )
  }
}

async function factsOf(flags: NorthstarFlags, io: Io): Promise<ReleaseFacts> {
  if (flags.facts === undefined) {
    throw new Error('No release facts were given. Run the command with --facts <file>.')
  }
  return readFacts(await jsonOf(flags.facts, io))
}

function off(io: Io, flag: string): number {
  io.err(`This feature is off. Set ${flag}=on to turn it on, then run again.`)
  return 1
}

/** baori risk: prints the release's risk in one sentence. */
export async function riskCommand(
  flags: NorthstarFlags,
  io: Io,
  seams: NorthstarSeams,
): Promise<number> {
  if (!flagOn(seams.env, NORTHSTAR_FLAGS.risk)) return off(io, NORTHSTAR_FLAGS.risk)
  io.out(riskSentence(await factsOf(flags, io)))
  return 0
}

/** baori trust-card: always prints the names preview first, then with --make the card image to download. */
export async function trustCardCommand(
  flags: NorthstarFlags,
  io: Io,
  seams: NorthstarSeams,
): Promise<number> {
  if (!flagOn(seams.env, NORTHSTAR_FLAGS.card)) return off(io, NORTHSTAR_FLAGS.card)
  const facts = await factsOf(flags, io)
  const preview = untick(previewNames(facts), flags.untick)
  for (const choice of preview) {
    io.err(`[${choice.ticked ? 'x' : ' '}] ${choice.name} (${choice.role})`)
  }
  if (!flags.make) {
    io.err('Untick a name with --untick "<name>", then add --make to make the image.')
    return 0
  }
  io.out(makeTrustCard(facts, preview))
  return 0
}
