import { checkEntries, entriesFormat, explain, type Entries, type Route } from '@baori/contract'

import { unsignedWebhook, webhookConnection } from '../../errors/config/webhooks.js'
import { invalidEntries } from '../../errors/entries.js'
import { accessOf } from '../../entries/group.js'
import { parseRepeatWindow } from '../../entries/rate-limit.js'
import { checkSchedule, scheduleWords } from '../../entries/Schedule.js'
import type { Project } from '../../project/load-project.js'
import { deliveriesOf } from './deliveries.js'
import { routeEvents } from './route-events.js'
import type { FoundRoute } from './run-entries.js'

/** How a route is named in a sentence: its kind, its agent and its file. */
const routeWhere = (route: { kind: string; agent: string; file: string }): string =>
  `The ${route.kind} route to ${route.agent} in ${route.file}`

function addressOf(route: FoundRoute): string {
  if (route.kind === 'mcp') return '/mcp'
  if (route.kind === 'webhook') return `/webhooks/${route.source ?? ''}`
  if (route.kind === 'schedule' || route.kind === 'sync') return scheduleWords(route.schedule ?? {})
  const prefix = route.group?.prefix === undefined ? '' : `/${route.group.prefix}`
  return `${prefix}${route.path ?? `/${route.agent}`}`
}

function scheduleOf(route: FoundRoute): Pick<Route, 'schedule'> {
  if (route.kind !== 'schedule' && route.kind !== 'sync') return {}
  const draft = route.schedule ?? {}
  checkSchedule(draft)
  const { cadence = 'daily', every, hour, minute, zone = 'UTC' } = draft
  const timed = hour === undefined ? {} : { hour, minute: minute ?? 0 }
  const schedule = { cadence, ...(every === undefined ? {} : { every }), ...timed, zone }
  return { schedule: schedule as NonNullable<Route['schedule']> }
}

const TOLERANCE = 300 as const

/** A webhook's signing, copied from its connection: names only, never the secret's value. */
function signingOf(
  project: Project,
  route: FoundRoute,
): Pick<Route, 'source' | 'signing' | 'events'> {
  if (route.kind !== 'webhook') return {}
  const where = routeWhere(route)
  const connection = route.signedWith
  if (connection === undefined) throw unsignedWebhook(where, route.source ?? '')
  const compiled = project.connections.connections[connection]
  if (compiled === undefined) {
    throw webhookConnection(where, connection, 'which config/connections.ts does not declare')
  }
  if (compiled.signing === undefined) {
    throw webhookConnection(where, connection, `whose driver ${compiled.driver} does not sign`)
  }
  const { scheme, secret, deliveryId, events, ...headers } = compiled.signing
  if (scheme === 'teams') {
    throw webhookConnection(where, connection, 'whose Teams token signs approval answers only')
  }
  const held = secret === undefined ? {} : { secret }
  const signing = { scheme, connection, ...held, tolerance: TOLERANCE, deliveryId, ...headers }
  const subscribed = routeEvents({ where, connection, declared: events, route })
  return { source: route.source ?? '', signing, ...subscribed }
}

function repeatOf(route: FoundRoute): Pick<Route, 'repeatWindow'> {
  return route.repeatWindow === undefined
    ? {}
    : { repeatWindow: parseRepeatWindow(route.repeatWindow) }
}

/** One route of entries.json, with its keys always in the schema's order. */
export function routeOf(project: Project, route: FoundRoute): Route {
  const module = project.moduleOf(route.agent)
  const prefix = route.kind === 'webhook' ? undefined : route.group?.prefix
  const schedule = scheduleOf(route)
  const { source, signing, events } = signingOf(project, route)
  return {
    kind: route.kind as Route['kind'],
    ...(source === undefined ? {} : { source }),
    ...(route.set === undefined ? {} : { set: route.set }),
    address: addressOf(route),
    agent: route.agent,
    ...(module === undefined ? {} : { module }),
    file: route.file,
    ...(prefix === undefined ? {} : { group: prefix }),
    ...accessOf(route, routeWhere(route)),
    ...schedule,
    ...(signing === undefined ? {} : { signing }),
    ...(events === undefined ? {} : { events }),
    ...repeatOf(route),
  }
}

const order = (a: Route, b: Route): number =>
  a.kind.localeCompare(b.kind, 'en') ||
  a.address.localeCompare(b.address, 'en') ||
  a.agent.localeCompare(b.agent, 'en')

/** Checks a compiled entries document against the contract. */
export function checkedEntries(document: unknown): Entries {
  const checked = checkEntries(document)
  if (!checked.ok) throw invalidEntries(explain(checked.problems).replace(/\n/g, '; '))
  return checked.value
}

/** The entries document: every route, sorted by kind, address and agent, schema-checked. */
export function compileEntries(project: Project, routes: readonly FoundRoute[]): Entries {
  const compiled = routes.map((route) => routeOf(project, route)).sort(order)
  const deliveries = deliveriesOf(project.config)
  return checkedEntries({
    entries: entriesFormat,
    routes: compiled,
    ...(deliveries === undefined ? {} : { deliveries }),
  })
}

/** The stable text of entries.json. */
export const entriesText = (entries: Entries): string => `${JSON.stringify(entries, null, 2)}\n`
