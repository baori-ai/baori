import type { ConnectorMetadata, ConnectorTool } from '@baori/contract'

import { badSetting } from '../../errors/config/connections.js'
import { isObject } from '../openapi/schema.js'
import { senderInput } from './package-mail.js'
import type { OptionTool } from './package-options.js'

type AllowList = NonNullable<ConnectorMetadata['allowList']>
type Request = NonNullable<ConnectorTool['request']>
type Settings = Readonly<Record<string, unknown>>
type Values = [string, ...string[]]

/** The plain setting a connection of the package lists its allowed values in, if the package has one. */
export function allowSetting(block: ConnectorMetadata): string[] {
  return block.allowList === undefined ? [] : [block.allowList.setting]
}

/**
 * The values a connection lists in its package's allow list, sorted and each once, or nothing when
 * it gives none. An empty list, or a value that is not a name, stops the build.
 */
export function allowedValues(
  block: ConnectorMetadata,
  connection: string,
  settings: Settings,
): Values | undefined {
  const list = block.allowList
  const given = list === undefined ? undefined : settings[list.setting]
  if (list === undefined || given === undefined) return undefined
  const values = Array.isArray(given) ? (given as unknown[]) : []
  const pattern = new RegExp(list.pattern, 'u')
  const bad = values.find((one) => typeof one !== 'string' || !pattern.test(one))
  if (values.length > 0 && bad === undefined)
    return [...new Set(values as string[])].sort() as Values
  const named = list.fields.join(list.separator)
  const why =
    values.length === 0
      ? `gives ${list.setting} no value. List the ${named} names it may reach in plain words`
      : `gives ${list.setting} the value ${String(bad)}, which is not one ${named} name`
  throw badSetting('config/connections.ts', connection, why)
}

const propertiesOf = (input: unknown): Record<string, unknown> =>
  isObject(input) && isObject(input.properties) ? input.properties : {}

const holds = (list: AllowList, input: unknown): boolean =>
  list.fields.every((field) => Object.hasOwn(propertiesOf(input), field))

/** Stops the build when a connection of a package with an allow list lists nothing. */
export function requireListed(
  block: ConnectorMetadata,
  connection: string,
  settings: Settings,
): void {
  const list = block.allowList
  if (list === undefined || settings[list.setting] !== undefined) return
  const named = list.fields.join(list.separator)
  const why = `needs ${list.setting}: the ${named} names it may reach, as a list in plain words`
  throw badSetting('config/connections.ts', connection, why)
}

/** An input whose allow list fields each take only the parts of the listed values. */
function allowInput(list: AllowList, values: Values, input: unknown): unknown {
  if (!holds(list, input) || !isObject(input)) return input
  const properties = propertiesOf(input)
  const narrowed = list.fields.map((field, at): [string, unknown] => {
    const parts = [...new Set(values.map((value) => value.split(list.separator)[at] ?? ''))]
    return [field, { ...(properties[field] as object), enum: parts.sort() }]
  })
  return { ...input, properties: { ...properties, ...Object.fromEntries(narrowed) } }
}

/**
 * The request of a tool on a connection with an allow list: the listed pairs the guard checks
 * before any request when the input holds the fields, and one term per listed value in a query
 * the guard composes.
 */
function allowRequest(
  list: AllowList,
  values: Values,
  [request, input]: readonly [Request, unknown],
): Request {
  if (request.refused !== undefined) return request
  const { fields, separator } = list
  const allowed = holds(list, input) ? { allowed: { fields, separator, values } } : {}
  const fixed = values.map((value) => `${list.term}${value}`)
  const compose = request.compose === undefined ? {} : { compose: { ...request.compose, fixed } }
  return { ...request, ...allowed, ...compose }
}

/** A package tool as a connection with an allow list gives it, and as it is without one. */
export function allowTool(
  block: ConnectorMetadata,
  values: Values | undefined,
  tool: ConnectorTool,
): ConnectorTool {
  const list = block.allowList
  if (list === undefined || values === undefined) return tool
  const request = tool.request ?? {}
  return {
    ...tool,
    input: allowInput(list, values, tool.input) as ConnectorTool['input'],
    request: allowRequest(list, values, [request, tool.input]),
  }
}

/** The listed values a signed delivery's event must name, for a package with an allow list. */
export function allowListed(
  block: ConnectorMetadata,
  settings: Settings,
): { listed: { field: string; values: Values } } | Record<string, never> {
  const list = block.allowList
  const given = list === undefined ? undefined : settings[list.setting]
  if (list === undefined || !Array.isArray(given) || given.length === 0) return {}
  const values = [...new Set(given.map(String))].sort() as Values
  return { listed: { field: list.event, values } }
}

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
  const named = settings[accountSetting]
  if (typeof named === 'string' && ACCOUNT.test(named)) return
  if (named === undefined && block.accountField === undefined) return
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

/** A tool's input as its connection settles it: its options and sender, then its account. */
export function settledInput(tool: OptionTool, settings: Settings, given: unknown): unknown {
  return accountInput(tool.block, settings, senderInput(tool, settings, given))
}
