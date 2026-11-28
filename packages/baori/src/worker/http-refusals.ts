import type { IncomingMessage } from 'node:http'

import { answerLimit } from './answer-shape.js'
import { isLocalHostHeader } from './local-host.js'
import {
  callRoutes,
  dropRoute,
  holdRoute,
  reportRoute,
  type CallRoute,
  type Fields,
  type FrontRoute,
} from './messages.js'

/** A refusal the front makes itself, before anything reaches the child. */
export interface Refusal {
  readonly status: 400 | 403 | 404 | 413 | 415
  readonly sentence: string
}

const isCallRoute = (route: string): route is CallRoute =>
  (callRoutes as readonly string[]).includes(route)

const frontRoutes: readonly string[] = [reportRoute, holdRoute, dropRoute]

const routeOf = (request: IncomingMessage): string => (request.url ?? '').split('?')[0] ?? ''

export const isHealth = (request: IncomingMessage): boolean =>
  request.method === 'GET' && routeOf(request) === '/health'

/** Host and Origin hold for every request, /health included. */
export function headerRefusal(request: IncomingMessage): Refusal | undefined {
  if (!isLocalHostHeader(request.headers.host)) {
    return { status: 403, sentence: 'The worker answers only a Host on this machine.' }
  }
  if (request.headers.origin !== undefined) {
    return { status: 403, sentence: 'The worker answers no request that names an Origin.' }
  }
  return undefined
}

/** The route of a call, or why this request is none. */
export function routeRefusal(request: IncomingMessage): Refusal | CallRoute | FrontRoute {
  const route = routeOf(request)
  if (request.method !== 'POST' || !(isCallRoute(route) || frontRoutes.includes(route))) {
    return {
      status: 404,
      sentence: `There is no ${String(request.method)} ${route} on the worker.`,
    }
  }
  const type = (request.headers['content-type'] ?? '').split(';')[0]?.trim().toLowerCase()
  if (type !== 'application/json') {
    return { status: 415, sentence: 'The worker reads application/json only.' }
  }
  return route as CallRoute | FrontRoute
}

/** Reads the whole body, keeping nothing once it is over the limit, and parses it to an object. */
export async function readObject(request: IncomingMessage): Promise<Refusal | { body: Fields }> {
  const chunks: Buffer[] = []
  let size = 0
  for await (const chunk of request as AsyncIterable<Buffer>) {
    size += chunk.length
    if (size <= answerLimit) chunks.push(chunk)
  }
  if (size > answerLimit) return { status: 413, sentence: 'The request body is over 16 MiB.' }
  return parsedBody(Buffer.concat(chunks).toString('utf8'))
}

function parsedBody(text: string): Refusal | { body: Fields } {
  const notAnObject: Refusal = { status: 400, sentence: 'The request body is not a JSON object.' }
  try {
    const body: unknown = JSON.parse(text)
    const isObject = typeof body === 'object' && body !== null && !Array.isArray(body)
    return isObject ? { body: body as Fields } : notAnObject
  } catch {
    return notAnObject
  }
}
