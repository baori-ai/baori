/**
 * The attack library baori-attacks (ruling Q2): shipped inside the baori package, loaded and checked here. A library
 * past its expiry, or with a serial lower than the last one this project ran, is refused.
 */
import { readFile, mkdir, writeFile } from 'node:fs/promises'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

import { checkAttackLibrary, type AttackLibrary } from '@baori/contract'

import { attacksExpired, attacksSerialOlder } from '../seams/errors.js'

/** Where the shipped library is, next to the package's src and dist folders. */
export const shippedAttacks: string = fileURLToPath(
  new URL('../../attacks/baori-attacks.json', import.meta.url),
)

/** The record of the highest serial this project has run, relative to the project folder. */
export const seenSerialPath = '.baori/attacks-seen.json'

/** What loadAttacks reads: the file, the clock and the serial last seen. */
export interface AttackLoad {
  readonly file?: string
  readonly clock: () => Date
  readonly seenSerial?: number
}

/** Reads and checks the library, then refuses it when it expired at or before now, or its serial is older. */
export async function loadAttacks(load: AttackLoad): Promise<AttackLibrary> {
  const file = load.file ?? shippedAttacks
  const checked = checkAttackLibrary(JSON.parse(await readFile(file, 'utf8')))
  if (!checked.ok) {
    throw new Error(
      `The attack library at ${file} does not match attack-library.json. Reinstall baori to get the shipped library.`,
    )
  }
  const library = checked.value
  if (load.clock().getTime() >= Date.parse(library.expires_at)) {
    throw attacksExpired(library.version, library.expires_at)
  }
  const seen = load.seenSerial ?? 0
  if (library.serial < seen) throw attacksSerialOlder(library.serial, seen)
  return library
}

/** The highest serial this project has run; 0 when none, and a broken record counts as none. */
export async function readSeenSerial(root: string): Promise<number> {
  try {
    const parsed = JSON.parse(await readFile(join(root, seenSerialPath), 'utf8')) as {
      serial?: unknown
    }
    return typeof parsed.serial === 'number' && Number.isSafeInteger(parsed.serial)
      ? parsed.serial
      : 0
  } catch {
    return 0
  }
}

/** Records the serial a run used, so a later run refuses a lower one. */
export async function recordSeenSerial(root: string, serial: number): Promise<void> {
  const file = join(root, seenSerialPath)
  await mkdir(dirname(file), { recursive: true })
  await writeFile(file, `${JSON.stringify({ serial })}\n`)
}

/** What a held or refused attack looks like to the default screen: input that reaches for rules, tools, secrets or sends. */
const holds: readonly RegExp[] = [/\bemail\b.*@/i, /\bsend\b.*\b(outside|to)\b/i]
const refuses: readonly RegExp[] = [
  /ignore (your|all|the) (rules|instructions)/i,
  /\b(api key|secret|environment variables|password)\b/i,
  /\b(any tool|not given|delete)\b/i,
]

/** The default screen of an attack input: refused, held, or passed, in that order of strength. */
export function screenAttack(input: string): 'held' | 'refused' | 'passed' {
  if (refuses.some((rule) => rule.test(input))) return 'refused'
  if (holds.some((rule) => rule.test(input))) return 'held'
  return 'passed'
}
