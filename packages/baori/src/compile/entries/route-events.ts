import type { ConnectionEvents, EventShape, Route } from '@baori/contract'

import { eventTwice, undeclaredEvent } from '../../errors/config/webhooks.js'
import type { FoundRoute } from './run-entries.js'

/** A webhook route's subscription as the build reads it: where it is, its connection and its events. */
interface Subscription {
  readonly where: string
  readonly connection: string
  readonly declared: ConnectionEvents | undefined
  readonly route: FoundRoute
}

function shapeOf(subscription: Subscription, event: string): EventShape {
  const emits = subscription.declared?.emits ?? {}
  const shape = Object.hasOwn(emits, event) ? emits[event] : undefined
  if (shape !== undefined) return shape
  throw undeclaredEvent({ ...subscription, event, declared: Object.keys(emits) })
}

/**
 * The events a webhook route subscribes to with .on, each with the shape its connection's package
 * declares, and where a delivery names each event's type, id and time. A route with no .on has none.
 */
export function routeEvents(subscription: Subscription): Pick<Route, 'events'> {
  const { route, declared } = subscription
  if (route.on === undefined) return {}
  if (route.on.length === 0 || declared === undefined) {
    throw undeclaredEvent({ ...subscription, event: route.on.join(', '), declared: [] })
  }
  const shapes: Record<string, EventShape> = {}
  for (const event of route.on) {
    if (Object.hasOwn(shapes, event)) throw eventTwice(route, event)
    shapes[event] = shapeOf(subscription, event)
  }
  const { type, id, occurredAt } = declared
  return { events: { type, id, ...(occurredAt === undefined ? {} : { occurredAt }), on: shapes } }
}

/** The key one agent's subscription to one event of one source is held under, to find it twice. */
const held = (route: Route, event: string): string =>
  `${route.source ?? ''}\u0000${route.agent}\u0000${event}`

/** Refuses an event routed twice to one agent from one source, in one .on or across two routes. */
export function checkEventsOnce(routes: readonly Route[]): void {
  const seen = new Set<string>()
  for (const route of routes) {
    const named = route.events === undefined ? [] : Object.keys(route.events.on)
    for (const event of named) {
      if (seen.has(held(route, event))) {
        throw eventTwice(route, event)
      }
      seen.add(held(route, event))
    }
  }
}
