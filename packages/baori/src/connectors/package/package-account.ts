import type { ConnectorMetadata } from '@baori/contract'

import { badSetting } from '../../errors/config/connections.js'
import { isObject } from '../openapi/schema.js'
import { senderInput } from './package-mail.js'
import type { OptionTool } from './package-options.js'

/** The setting a connection names its own vendor account in. */
export const accountSetting = 'account'

const ACCOUNT = /^[A-Za-z0-9_-]{1,64}$/u

type Settings = Readonly<Record<string, unknown>>

/** The settings a package reads an account from: account, when its paths or its events name one. */
export function accountSettings(block: ConnectorMetadata): string[] {
  return block.accountField === undefined && block.webhook?.account === undefined
    ? []
    : [accountSetting]
}

/** Stops the build when a connection of a package whose paths name an account names none, or one that is not a plain id. */
export function requireAccount(
  block: ConnectorMetadata,
  connection: string,
  settings: Settings,
): void {
  if (block.accountField === undefined) return
  const named = settings[accountSetting]
  if (typeof named === 'string' && ACCOUNT.test(named)) return
  throw badSetting(
    'config/connections.ts',
    connection,
    `needs account: the vendor account id its calls reach, such as the ${block.accountField} of the account, in plain words`,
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
  return {
    ...input,
    properties: { ...properties, [field]: { ...held, const: named, default: named } },
  }
}

/** A tool's input as its connection settles it: its options and sender, then its account. */
export function settledInput(tool: OptionTool, settings: Settings, given: unknown): unknown {
  return accountInput(tool.block, settings, senderInput(tool, settings, given))
}
