import type { ConnectorTool } from '@baori/contract'

import { contentSchema, flat, TEXT } from './input-schema.js'
import { isObject, jsonSchema } from './schema.js'

type Json = Readonly<Record<string, unknown>>
type Request = NonNullable<ConnectorTool['request']>

const FORM = 'application/x-www-form-urlencoded'

function listed(parameters: unknown): Json[] {
  return Array.isArray(parameters) ? (parameters as unknown[]).filter(isObject) : []
}

function mediaTypes(body: unknown): string[] {
  const content = isObject(body) && isObject(body.content) ? body.content : {}
  return Object.keys(content).map((type) => type.split(';')[0]?.trim() ?? '')
}

const SENT =
  /^application\/(?:[\w.+-]*\+)?json$|^application\/x-www-form-urlencoded$|^text\/plain$/u

function refusal(parameters: readonly Json[], body: unknown): string | undefined {
  const sent = parameters.find((one) => one.in === 'header' || one.in === 'cookie')
  if (sent !== undefined) {
    return `its parameter ${String(sent.name)} is a ${String(sent.in)}, which the guard does not send live`
  }
  const types = mediaTypes(body)
  if (types.length > 0 && !types.some((type) => SENT.test(type))) {
    return `its body is ${types.join(' or ')}, which the guard does not send live`
  }
  return undefined
}

function bodyOf(body: unknown, taken: Json): Pick<Request, 'body' | 'encoding'> {
  const schema = jsonSchema(contentSchema(body, true))
  if (schema === undefined) return { body: 'none' }
  const sent = mediaTypes(body).find((type) => SENT.test(type))
  const encoding = sent === FORM ? 'form' : sent === TEXT ? 'text' : 'json'
  return { body: flat(schema, taken) === undefined ? 'whole' : 'flat', encoding }
}

/**
 * How the guard calls one operation live, outside the tool's hash: where each path and query
 * parameter goes and how the body is held and encoded, or the one reason it cannot be called live.
 */
export function requestOf(shared: unknown, operation: Json): Request {
  const parameters = [...listed(shared), ...listed(operation.parameters)]
  const refused = refusal(parameters, operation.requestBody)
  if (refused !== undefined) return { refused }
  const placed = parameters.filter(
    (one) => typeof one.name === 'string' && (one.in === 'path' || one.in === 'query'),
  )
  const into = Object.fromEntries(placed.map((one) => [String(one.name), String(one.in)]))
  const request: Request = bodyOf(operation.requestBody, into)
  if (placed.length > 0) request.in = into as NonNullable<Request['in']>
  return request
}
