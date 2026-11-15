import type { ConnectorMetadata, ConnectorTool } from '@baori/contract'

import { badSetting } from '../../errors/config/connections.js'
import { isObject } from '../openapi/schema.js'

type Option = NonNullable<ConnectorMetadata['options']>[string]
type Settings = Readonly<Record<string, unknown>>

/** A schema with the values of the named field, at any depth, narrowed to the given list. */
function withEnum(schema: unknown, field: string, values: readonly string[]): unknown {
  if (Array.isArray(schema)) return schema.map((part) => withEnum(part, field, values))
  if (!isObject(schema)) return schema
  const parts = Object.entries(schema).map(([key, value]): [string, unknown] => {
    if (key !== 'properties' || !isObject(value)) return [key, withEnum(value, field, values)]
    const fields = Object.entries(value).map(([name, inner]): [string, unknown] => {
      const deep = withEnum(inner, field, values)
      return [name, name === field && isObject(deep) ? { ...deep, enum: [...values] } : deep]
    })
    return [key, Object.fromEntries(fields)]
  })
  return Object.fromEntries(parts)
}

/** The values a connection chose for one option, or the option's default when it chose none. */
interface Named {
  readonly connection: string
  readonly setting: string
}

function chosen({ connection, setting }: Named, option: Option, given: unknown): string[] {
  if (given === undefined) return [...option.default]
  if (given === null) {
    const why = `reads ${setting} through env(). Write the list in plain words, it is not a secret`
    throw badSetting('config/connections.ts', connection, why)
  }
  const known = new Set(option.values)
  const list = Array.isArray(given) ? (given as unknown[]) : []
  const bad = list.find((one) => typeof one !== 'string' || !known.has(one))
  if (list.length > 0 && bad === undefined) return [...new Set(list as string[])]
  const why =
    list.length === 0
      ? `gives ${setting} no value. List one or more of ${option.values.join(', ')}`
      : `gives ${setting} the value ${String(bad)}, which is not one of ${option.values.join(', ')}`
  throw badSetting('config/connections.ts', connection, why)
}

/** One tool of a package, as the connection that gives it names it. */
export interface OptionTool {
  readonly block: ConnectorMetadata
  readonly connection: string
  readonly tool: string
}

/**
 * The input of one package tool with each option the package declares for it narrowed to the
 * values the connection's settings choose, or to the option's default.
 */
export function optionInput(
  { block, connection, tool }: OptionTool,
  settings: Settings,
  input: unknown,
): unknown {
  return Object.entries(block.options ?? {})
    .filter(([, option]) => option.tool === tool)
    .reduce((narrowed, [setting, option]) => {
      const values = chosen({ connection, setting }, option, settings[setting])
      return withEnum(narrowed, option.field, values)
    }, input)
}

type Request = NonNullable<ConnectorTool['request']>

/** The request of a tool that composes a query: the composed fields stay out of the plain query. */
export function composed(
  request: Request,
  compose: ConnectorMetadata['tools'][string]['compose'],
): Request {
  if (compose === undefined || request.refused !== undefined) return request
  return { ...request, compose: { ...compose, terms: { ...compose.terms } } }
}
