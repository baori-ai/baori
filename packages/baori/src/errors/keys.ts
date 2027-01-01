import { BuildError } from './BuildError.js'

/** The catalog entries of baori key, key:presence among them. */
export const keyCodes = [
  'key-bad-name',
  'key-reserved',
  'key-taken',
  'key-bad-permission',
  'key-bad-expiry',
  'key-unknown',
  'key-file-broken',
  'key-presence-cancelled',
  'key-presence-timeout',
  'key-presence-none',
  'key-presence-file-taken',
] as const

const make =
  'Run baori key:create <name> --can <agent>:run,<group>:*,operator,personal-data [--expires <days>d].'

export function keyBadName(name: string): BuildError {
  return new BuildError(
    'key-bad-name',
    `A key name is lowercase words joined by hyphens, and ${name} is not one. ${make}`,
  )
}

export function keyReserved(): BuildError {
  return new BuildError(
    'key-reserved',
    'DEV_KEY is the built-in dev key: it cannot be made, changed or revoked. Pick another name.',
  )
}

export function keyTaken(name: string): BuildError {
  return new BuildError(
    'key-taken',
    `A key named ${name} already exists and still works. Pick another name, or revoke it first with baori key:revoke ${name}.`,
  )
}

export function keyBadPermission(given: string): BuildError {
  return new BuildError(
    'key-bad-permission',
    `${given || 'Nothing'} is not a permission. A key holds <agent>:run, <group>:*, operator or personal-data, and never a bare *. ${make}`,
  )
}

export function keyBadExpiry(given: string): BuildError {
  return new BuildError(
    'key-bad-expiry',
    `--expires takes a whole number of days of 1 or more, written like 30d, and ${given} is not one. ${make}`,
  )
}

export function keyUnknown(name: string): BuildError {
  return new BuildError(
    'key-unknown',
    `There is no key named ${name}. Run baori key:list to see the keys.`,
  )
}

export function keyFileBroken(reason: string): BuildError {
  return new BuildError(
    'key-file-broken',
    `.baori/keys.json cannot be read: ${reason}. Fix or remove the file, then make the keys again.`,
  )
}
