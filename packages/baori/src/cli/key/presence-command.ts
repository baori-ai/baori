import { createPublicKey, type KeyObject } from 'node:crypto'
import { mkdir, readFile, writeFile } from 'node:fs/promises'
import { dirname, resolve } from 'node:path'
import { parseArgs } from 'node:util'

import {
  installedHelperPath,
  installedKey,
  thisLaptop,
  type HeldKey,
  type Laptop,
  type PresenceStore,
} from '@baori/signer'

import type { BuildError } from '../../errors/BuildError.js'
import { badFlag } from '../../errors/cli.js'
import {
  presenceCancelled,
  presenceFileTaken,
  presenceNoKey,
  presenceTimeout,
} from '../../errors/key/presence.js'
import type { Io } from '../io.js'
import { asBuildError } from './signer-refusal.js'

/** The usage of baori key:presence, for its refusals and its help. */
export const usage = 'baori key:presence [--out <file>]'
const usualFile = '.baori/trust/presence-key.pem'

/** The laptop key:presence reads the installed helper of; a test gives its own. */
export interface PresenceHome {
  readonly laptop: Laptop
  readonly installed?: string | undefined
}

/** The file key:presence writes, relative to the working folder. */
export function presenceFlagsOf(args: readonly string[]): string {
  const parsed = parseArgs({
    args: [...args],
    options: { out: { type: 'string' } },
    allowPositionals: true,
    strict: false,
  })
  const unknown = Object.keys(parsed.values).find((name) => name !== 'out')
  if (unknown !== undefined) throw badFlag(`baori key:presence has no flag --${unknown}`, usage)
  if (parsed.positionals.length > 0) throw badFlag('baori key:presence takes no name', usage)
  const { out } = parsed.values
  if (out === undefined) return usualFile
  if (typeof out !== 'string' || out === '') throw badFlag('--out needs a value', usage)
  return out
}

/** How a person makes the key of this device, which is theirs to do and no command of Baori's. */
const makingOne = ({ laptop, installed }: PresenceHome): string =>
  laptop.platform === 'darwin'
    ? `Make one with "${installed ?? installedHelperPath(laptop) ?? ''}" create`
    : "Make a P-256 key in the signature slot of your hardware key with its maker's own tool, such as ykman piv keys generate"

const told = (error: unknown, home: PresenceHome): unknown => {
  const known: Readonly<Record<string, () => BuildError>> = {
    'signer-cancelled': presenceCancelled,
    'signer-helper-timeout': presenceTimeout,
    'signer-helper-no-key': () => presenceNoKey(makingOne(home)),
  }
  const code = (error as { readonly code?: unknown } | undefined)?.code
  return typeof code === 'string' && Object.hasOwn(known, code)
    ? known[code]?.()
    : asBuildError(error)
}

const publicKeyIn = (bytes: Buffer): KeyObject | undefined => {
  try {
    return bytes.includes('BEGIN PUBLIC KEY')
      ? createPublicKey(bytes)
      : createPublicKey({ key: bytes, format: 'der', type: 'spki' })
  } catch {
    return undefined
  }
}

/** Writes the key once: the same key already there stays as it is, and any other file is never written over. */
async function keep(io: Io, file: string, key: KeyObject): Promise<boolean> {
  const path = resolve(io.cwd, file)
  await mkdir(dirname(path), { recursive: true, mode: 0o700 })
  try {
    await writeFile(path, key.export({ type: 'spki', format: 'pem' }), { flag: 'wx' })
    return true
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code !== 'EEXIST') throw error
  }
  if (publicKeyIn(await readFile(path))?.equals(key) !== true) throw presenceFileTaken(file)
  return false
}

const stores: Readonly<Record<PresenceStore, string>> = {
  'secure-enclave': 'the Secure Enclave of this Mac',
  'hardware-key': 'a hardware key',
}

/**
 * baori key:presence: reads the public key of this device from the installed presence helper into the file baori deploy
 * --presence-key takes. It writes that file and nothing else, and makes, changes and replaces no key.
 */
export async function presenceCommand(
  file: string,
  io: Io,
  home: PresenceHome = { laptop: thisLaptop() },
): Promise<number> {
  let held: HeldKey
  try {
    held = await installedKey({ project: { root: io.cwd, id: '' }, ...home })
  } catch (error) {
    throw told(error, home)
  }
  const spki = Buffer.from(held.publicKey, 'base64')
  const wrote = await keep(io, file, createPublicKey({ key: spki, format: 'der', type: 'spki' }))
  io.out(
    wrote ? `Wrote the public key to ${file}.` : `${file} already holds this key, and stays as is.`,
  )
  io.out(`Key id: ${held.keyid}`)
  io.out(
    `Key store: ${stores[held.store]}, as the presence helper says. Baori cannot check where a key sits.`,
  )
  io.out(
    `Next: baori deploy --target server --to https://<your runtime address> --presence-key ${file}`,
  )
  return 0
}
