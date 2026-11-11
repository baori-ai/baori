import { badWay, laterKind } from '../errors/entries.js'
import { webhookString } from '../errors/config/webhooks.js'

/** A way in read from its string: http with an optional path, or mcp. */
export type Way = { readonly kind: 'http'; readonly path?: string } | { readonly kind: 'mcp' }

const PATH = /^\/[A-Za-z0-9._~\-/]*$/

/** Checks an http path: it starts with a slash and holds only path characters. */
export function checkedPath(path: string, way = `http:${path}`): string {
  if (!PATH.test(path)) throw badWay(way)
  return path
}

/** Reads one way string such as http:/refunds, http or mcp. */
export function parseWay(way: string): Way {
  if (way === 'mcp') return { kind: 'mcp' }
  if (way === 'http') return { kind: 'http' }
  if (way.startsWith('http:')) return { kind: 'http', path: checkedPath(way.slice(5), way) }
  if (way.startsWith('webhook')) throw webhookString(way)
  if (way === 'chat') throw laterKind(way)
  throw badWay(way)
}

const SOURCE = /^[a-z0-9][a-z0-9-]*$/

/** Checks a webhook source: lowercase letters, digits and hyphens, as webhook:<source> in agent.yaml. */
export function checkedSource(source: string): string {
  if (!SOURCE.test(source)) throw badWay(`webhook:${source}`)
  return source
}
