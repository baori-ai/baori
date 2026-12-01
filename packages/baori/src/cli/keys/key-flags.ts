import { parseArgs } from 'node:util'

import { badFlag } from '../../errors/cli.js'
import { keyBadExpiry, keyBadName, keyBadPermission, keyReserved } from '../../errors/keys.js'

const NAME = /^[a-z][a-z0-9-]*$/
const PERMISSION = /^(operator|personal-data|[a-z][a-z0-9-]*:(run|\*))$/
const EXPIRY = /^([1-9][0-9]*)d$/

export const keyUsages = {
  create: 'baori key:create <name> --can <permission,...> [--expires <days>d]',
  list: 'baori key:list [--json]',
  revoke: 'baori key:revoke <name>',
} as const

/** What key:create was asked for. */
export interface CreateFlags {
  readonly name: string
  readonly permissions: readonly string[]
  readonly days?: number
}

/** A key name as a command takes it: DEV_KEY and a name outside the pattern are refused. */
export function keyNameOf(given: string | undefined, usage: string): string {
  if (given === undefined || given.startsWith('-')) throw badFlag('Name the key', usage)
  if (given === 'DEV_KEY') throw keyReserved()
  if (!NAME.test(given)) throw keyBadName(given)
  return given
}

function stringFlag(value: unknown): string | undefined {
  return typeof value === 'string' ? value : undefined
}

export function createFlagsOf(args: readonly string[]): CreateFlags {
  const options = { can: { type: 'string' }, expires: { type: 'string' } } as const
  const parsed = parseArgs({ args: [...args], options, allowPositionals: true, strict: false })
  const name = keyNameOf(parsed.positionals[0], keyUsages.create)
  if (parsed.positionals.length > 1)
    throw badFlag('baori key:create takes one name', keyUsages.create)
  const can = stringFlag(parsed.values.can) ?? ''
  const permissions = can.split(',').map((one) => one.trim())
  const wrong = permissions.find((one) => !PERMISSION.test(one))
  if (wrong !== undefined) throw keyBadPermission(wrong)
  const expires = stringFlag(parsed.values.expires)
  if (expires === undefined) return { name, permissions }
  const days = EXPIRY.exec(expires)?.[1]
  if (days === undefined) throw keyBadExpiry(expires)
  return { name, permissions, days: Number(days) }
}
