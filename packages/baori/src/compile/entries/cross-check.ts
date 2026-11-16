import type { Entries, Plan, Route } from '@baori/contract'

import { duplicateSource, webhookPath } from '../../errors/config/webhooks.js'
import { duplicatePath, reservedPath, scheduleInput, undeclaredKind } from '../../errors/entries.js'
import type { Project } from '../../project/load-project.js'
import type { CompileWarning } from '../unused.js'
import { checkEventsOnce } from './route-events.js'
import { requiredOf, type JsonSchema } from '../scope.js'

const routed = ['http', 'mcp', 'schedule']
const reserved = /^\/(?:api|assets|mcp)(?:\/|$)/
const webhooks = /^\/webhooks(?:\/|$)/

/** The kind a route is declared by in agent.yaml: webhook:<source> for a webhook. */
const declaredKind = (route: Pick<Route, 'kind' | 'source'>): string =>
  route.kind === 'webhook' ? `webhook:${route.source ?? ''}` : route.kind

/** An http address as the guard matches it: no trailing slash, except the root. */
const pathKey = (address: string): string =>
  address.length > 1 ? address.replace(/\/+$/, '') : address

function checkPaths(routes: readonly Route[]): void {
  const seen = new Map<string, Route>()
  for (const route of routes.filter(({ kind }) => kind === 'http')) {
    const key = pathKey(route.address)
    if (key === '/' || reserved.test(key)) throw reservedPath(route.address, route.file)
    if (webhooks.test(key)) throw webhookPath(route.address, route.file)
    const first = seen.get(key)
    if (first !== undefined) throw duplicatePath(key, first.file, route.file)
    seen.set(key, route)
  }
}

/** Two webhooks may share a source only when one connection signs both and at most one has no .on. */
function sharesSource(first: Route, route: Route): boolean {
  return (
    first.auth.connection === route.auth.connection &&
    (first.events !== undefined || route.events !== undefined)
  )
}

function checkSources(routes: readonly Route[]): void {
  const seen = new Map<string, Route[]>()
  for (const route of routes.filter(({ kind }) => kind === 'webhook')) {
    const source = route.source ?? ''
    const earlier = seen.get(source) ?? []
    const clash = earlier.find((first) => !sharesSource(first, route))
    if (clash !== undefined) throw duplicateSource(source, clash.file, route.file)
    seen.set(source, [...earlier, route])
  }
  checkEventsOnce(routes)
}

function checkDeclared(project: Project, route: Route): void {
  if (route.kind === 'sync') return
  const declared = project.manifest(route.agent).entry ?? []
  const kind = declaredKind(route)
  if (!declared.includes(kind)) {
    throw undeclaredKind({ ...route, kind }, project.manifestFile(route.agent))
  }
}

function checkScheduleInput(route: Route, plans: ReadonlyMap<string, Plan>): void {
  const input = plans.get(route.agent)?.input as JsonSchema | undefined
  if (route.kind === 'schedule' && input !== undefined && requiredOf(input).length > 0) {
    throw scheduleInput(route.agent, route.file, requiredOf(input))
  }
}

function warningOf(agent: string, kind: string, routes: readonly Route[]): string | undefined {
  if (!routed.includes(kind) && !kind.startsWith('webhook:'))
    return `${agent} declares ${kind}, which no entry API offers yet, so nothing routes it`
  const has = routes.some((route) => route.agent === agent && declaredKind(route) === kind)
  return has
    ? undefined
    : `${agent} may be reached by ${kind}, but entries/ gives it no ${kind} route`
}

function warningsOf(project: Project, routes: readonly Route[]): CompileWarning[] {
  const warnings: CompileWarning[] = []
  for (const agent of project.agents) {
    const file = project.manifestFile(agent)
    for (const kind of project.manifest(agent).entry ?? []) {
      const message = warningOf(agent, kind, routes)
      if (message !== undefined) warnings.push({ file, message })
    }
  }
  return warnings
}

/**
 * Refuses a route the manifest does not allow, two routes on one http path or one webhook source, a
 * guard path, an http path under /webhooks, and a schedule on an agent whose input has required
 * fields; warns for a declared kind with no route.
 */
export function crossCheck(
  project: Project,
  entries: Entries,
  plans: ReadonlyMap<string, Plan>,
): CompileWarning[] {
  checkPaths(entries.routes)
  checkSources(entries.routes)
  for (const route of entries.routes) {
    checkDeclared(project, route)
    checkScheduleInput(route, plans)
  }
  return warningsOf(project, entries.routes)
}
