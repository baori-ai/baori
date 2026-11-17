import { isObject, jsonSchema } from './schema.js'

type Json = Readonly<Record<string, unknown>>

interface Parameter {
  readonly name: string
  readonly in: string
  readonly required: boolean
  readonly schema: unknown
}

function parametersOf(listed: unknown): Parameter[] {
  const all = Array.isArray(listed) ? (listed as unknown[]) : []
  return all.filter(isObject).flatMap((one): Parameter[] => {
    const { name, in: place, required, schema } = one
    if (typeof name !== 'string' || (place !== 'path' && place !== 'query')) return []
    return [{ name, in: place, required: required === true || place === 'path', schema }]
  })
}

const BODY = /^application\/(?:[\w.+-]*\+)?json$|^application\/x-www-form-urlencoded$/u

/** A request body the guard sends as its text, as it is. */
export const TEXT = 'text/plain'

/** The schema of the first JSON or form content of a body or a response, or of a request's text, when it has one. */
export function contentSchema(holder: unknown, sent = false): unknown {
  const content = isObject(holder) && isObject(holder.content) ? holder.content : {}
  const type = Object.keys(content).find((one) => {
    const media = one.split(';')[0]?.trim() ?? ''
    return BODY.test(media) || (sent && media === TEXT)
  })
  const media = type === undefined ? undefined : content[type]
  return isObject(media) ? media.schema : undefined
}

interface Fields {
  readonly properties: Readonly<Record<string, unknown>>
  readonly required: readonly string[]
}

/** The fields of a body that is an object whose fields clash with no parameter, or nothing. */
export function flat(
  schema: unknown,
  taken: Readonly<Record<string, unknown>>,
): Fields | undefined {
  if (!isObject(schema) || schema.type !== 'object' || !isObject(schema.properties)) {
    return undefined
  }
  if (Object.keys(schema.properties).some((name) => name in taken)) return undefined
  const required = Array.isArray(schema.required) ? (schema.required as string[]) : []
  return { properties: schema.properties, required }
}

function withBody(fields: Fields, requestBody: unknown): Fields {
  const schema = jsonSchema(contentSchema(requestBody, true))
  if (schema === undefined) return fields
  const needed = isObject(requestBody) && requestBody.required === true
  const body = flat(schema, fields.properties) ?? {
    properties: { body: schema },
    required: ['body'],
  }
  return {
    properties: { ...fields.properties, ...body.properties },
    required: [...fields.required, ...(needed ? body.required : [])],
  }
}

/**
 * The input of one operation as one object: its path and query parameters by name, the path's own
 * first and the operation's over them, then the fields of its JSON body. A body that is no object,
 * or that has a field named like a parameter, sits whole under body.
 */
export function inputSchema(shared: unknown, operation: Json): object {
  const named = new Map<string, Parameter>()
  for (const one of [...parametersOf(shared), ...parametersOf(operation.parameters)]) {
    named.set(`${one.in} ${one.name}`, one)
  }
  const parameters = [...named.values()]
  const fields = withBody(
    {
      properties: Object.fromEntries(
        parameters.map((one) => [one.name, jsonSchema(one.schema ?? {})]),
      ),
      required: parameters.filter((one) => one.required).map((one) => one.name),
    },
    operation.requestBody,
  )
  const required = [...new Set(fields.required)]
  return {
    type: 'object',
    ...(required.length === 0 ? {} : { required }),
    additionalProperties: false,
    properties: fields.properties,
  }
}

/** What the guard gives for an answer that is not JSON, such as a file: its text and its media type. */
const MEDIA_ANSWER = {
  type: 'object',
  additionalProperties: false,
  required: ['content', 'mediaType'],
  properties: { content: { type: 'string' }, mediaType: { type: 'string' } },
}

/** Whether an answer has a body in a media type other than JSON or a form. */
function answersMedia(holder: unknown): boolean {
  const content = isObject(holder) && isObject(holder.content) ? holder.content : {}
  return Object.keys(content).some((type) => !BODY.test(type.split(';')[0]?.trim() ?? ''))
}

/**
 * The output of one operation: the schema of its first 2xx answer with a JSON body; content and
 * mediaType for one whose 2xx answers are of another media type, such as a file; else an object of
 * the headers its 2xx answers declare, none required.
 */
export function outputSchema(operation: Json): object {
  const responses = isObject(operation.responses) ? operation.responses : {}
  const codes = Object.keys(responses)
    .filter((code) => /^2\d\d$/u.test(code))
    .sort()
  for (const code of codes) {
    const schema = jsonSchema(contentSchema(responses[code]))
    if (isObject(schema)) return schema
  }
  const media = codes.some((code) => answersMedia(responses[code]))
  return media
    ? structuredClone(MEDIA_ANSWER)
    : {
        type: 'object',
        additionalProperties: false,
        properties: Object.fromEntries(codes.flatMap((code) => headersOf(responses[code]))),
      }
}

/** The headers a 2xx answer with no body declares, each by its lowercase name, as the guard gives them. */
function headersOf(answer: unknown): [string, { type: 'string' }][] {
  const headers = isObject(answer) && isObject(answer.headers) ? answer.headers : {}
  return Object.keys(headers).map((name) => [name.toLowerCase(), { type: 'string' }])
}
