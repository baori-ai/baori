/** The vendor account a connection of a connector package names: its shape, the refusals and the fixed tool input. */
import type { ConnectorMetadata } from '@baori/contract'

import { badSetting } from '../../../errors/config/connections.js'
import { isObject } from '../../openapi/schema.js'
import type { ConnectorPackage } from '../registry.js'

type Settings = Readonly<Record<string, unknown>>

/** The setting a connection names its own vendor account in. */
const accountSetting = 'account'

const ACCOUNT = /^[A-Za-z0-9_-]{1,64}$/u

/** The settings a package reads an account from: account, when its paths or its events name one. */
export function accountSettings(block: ConnectorMetadata): string[] {
  return block.accountField === undefined && block.webhook?.account === undefined
    ? []
    : [accountSetting]
}

/**
 * Refuses an account that was given but is not a plain vendor id, so nobody is told to add one that is there. Gives
 * whether the settings hold a good one.
 */
export function accountGiven(
  block: ConnectorMetadata,
  connection: string,
  settings: Settings,
): boolean {
  const named = settings[accountSetting]
  const field = block.accountField ?? block.webhook?.account
  if (field === undefined || typeof named !== 'string' || named === '') return false
  if (ACCOUNT.test(named)) return true
  throw badSetting(
    'config/connections.ts',
    connection,
    `has an account that is not a plain vendor id: give the ${field} of the account, 1 to 64 letters, digits, hyphens or underscores`,
  )
}

/**
 * Stops the build when a connection of a package whose paths name an account names none, or one that is not a plain
 * id. A package whose events alone name the account may leave it out (its signing then holds none and the guard
 * refuses every event), but an account it names must be a plain id (P5-14).
 */
export function requireAccount(
  block: ConnectorMetadata,
  connection: string,
  settings: Settings,
): void {
  const field = block.accountField ?? block.webhook?.account
  if (field === undefined) return
  if (accountGiven(block, connection, settings)) return
  if (settings[accountSetting] === undefined && block.accountField === undefined) return
  throw badSetting(
    'config/connections.ts',
    connection,
    `needs account: the vendor account id its calls and events reach, such as the ${field} of the account, in plain words`,
  )
}

/**
 * A tool's input with its account field fixed to the connection's own account: the one value the
 * schema accepts and the value the guard fills in, so no call reaches another account.
 */
export function accountInput(
  block: ConnectorMetadata,
  settings: Settings,
  input: unknown,
): unknown {
  const field = block.accountField
  const named = settings[accountSetting]
  if (field === undefined || typeof named !== 'string' || !isObject(input)) return input
  const properties = isObject(input.properties) ? input.properties : {}
  const held = properties[field]
  if (!isObject(held)) return input
  const required = Array.isArray(input.required)
    ? { required: input.required.filter((one) => one !== field) }
    : {}
  return {
    ...input,
    ...required,
    properties: { ...properties, [field]: { ...held, const: named, default: named } },
  }
}

/** Refuses a misshapen account in a compiled connections file, before the file's own check hides it. */
export function refuseBadAccounts(file: unknown, packages: readonly ConnectorPackage[]): void {
  const connections = isObject(file) && isObject(file.connections) ? file.connections : {}
  for (const [name, one] of Object.entries(connections)) {
    const { driver, settings } = isObject(one) ? one : {}
    const pack = packages.find(({ block }) => block.driver === driver)
    if (pack !== undefined && isObject(settings)) accountGiven(pack.block, name, settings)
  }
}
