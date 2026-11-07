import { checkEntries, entriesFormat, explain, type Entries, type Route } from '@baori/contract'

import { invalidEntries } from '../../errors/entries.js'
import { accessOf } from '../../entries/group.js'
import { checkSchedule, scheduleWords } from '../../entries/Schedule.js'
import type { Project } from '../../project/load-project.js'
import type { FoundRoute } from './run-entries.js'

/** How a route is named in a sentence: its kind, its agent and its file. */
export const routeWhere = (route: { kind: string; agent: string; file: string }): string =>
  `The ${route.kind} route to ${route.agent} in ${route.file}`

function addressOf(route: FoundRoute): string {
  if (route.kind === 'mcp') return '/mcp'
  if (route.kind === 'schedule') return scheduleWords(route.schedule ?? {})
  const prefix = route.group?.prefix === undefined ? '' : `/${route.group.prefix}`
  return `${prefix}${route.path ?? `/${route.agent}`}`
}

function scheduleOf(route: FoundRoute): Pick<Route, 'schedule'> {
  if (route.kind !== 'schedule') return {}
  const draft = route.schedule ?? {}
  checkSchedule(draft)
  const { cadence = 'daily', every, hour, minute, zone = 'UTC' } = draft
  const timed = hour === undefined ? {} : { hour, minute: minute ?? 0 }
  const schedule = { cadence, ...(every === undefined ? {} : { every }), ...timed, zone }
  return { schedule: schedule as NonNullable<Route['schedule']> }
}

/** One route of entries.json, with its keys always in the schema's order. */
export function routeOf(project: Project, route: FoundRoute): Route {
  const module = project.moduleOf(route.agent)
  const prefix = route.group?.prefix
  const schedule = scheduleOf(route)
  return {
    kind: route.kind as Route['kind'],
    address: addressOf(route),
    agent: route.agent,
    ...(module === undefined ? {} : { module }),
    file: route.file,
    ...(prefix === undefined ? {} : { group: prefix }),
    ...accessOf(route, routeWhere(route)),
    ...schedule,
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
  return checkedEntries({ entries: entriesFormat, routes: compiled })
}

/** The stable text of entries.json. */
export const entriesText = (entries: Entries): string => `${JSON.stringify(entries, null, 2)}\n`
