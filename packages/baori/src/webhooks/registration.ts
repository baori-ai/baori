import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

import {
  checkConnections,
  checkEntries,
  type Connections,
  type ConnectorMetadata,
  type Route,
} from '@baori/contract'

/** How a package says its vendor registers a webhook. */
type WebhookRegistration = NonNullable<NonNullable<ConnectorMetadata['webhook']>['registration']>

import { connectorPackages } from '../connectors/package/registry.js'
import { mcpPackagesOf } from '../connectors/package/package-mcp.js'
import { connectionsFile } from '../cli/build/config-files.js'
import { entriesFile } from '../cli/build/plans-folder.js'

/**
 * One connection's webhook as the build names it: the route's path, the events its ways in subscribe to, the env
 * key of its signing secret, how its package says the vendor registers it, and whether it signs in as a person.
 */
export interface WebhookPlan {
  readonly connection: string
  readonly path: string
  readonly events: readonly string[]
  readonly secretKey?: string
  readonly registration?: WebhookRegistration
  readonly person: boolean
}

function read(root: string, file: string): unknown {
  return JSON.parse(readFileSync(join(root, file), 'utf8')) as unknown
}

function connectionsIn(root: string): Connections | undefined {
  if (!existsSync(join(root, connectionsFile))) return undefined
  const checked = checkConnections(read(root, connectionsFile))
  return checked.ok ? checked.value : undefined
}

function webhookRoutes(root: string): Route[] {
  if (!existsSync(join(root, entriesFile))) return []
  const checked = checkEntries(read(root, entriesFile))
  if (!checked.ok) return []
  return checked.value.routes.filter(
    (route) => route.kind === 'webhook' && route.auth.connection !== undefined,
  )
}

/** The registration each connection's connector package declares, by connection name. */
function registrations(root: string, connections: Connections): Map<string, WebhookRegistration> {
  const packages = connectorPackages(root)
  const packs = new Map(packages.map((pack) => [pack.block.driver, pack]))
  const backed = mcpPackagesOf(connections, packages)
  const found = new Map<string, WebhookRegistration>()
  for (const [name, connection] of Object.entries(connections.connections)) {
    const declared = (backed.get(name) ?? packs.get(connection.driver))?.block.webhook?.registration
    if (declared !== undefined) found.set(name, declared)
  }
  return found
}

/** What a plan is read from: the compiled connections and the registration each package declares. */
interface Sources {
  readonly connections: Connections
  readonly declared: Map<string, WebhookRegistration>
}

/** The named fields that hold a value, so an absent one is left out rather than undefined. */
function defined<T extends object>(fields: T): { [K in keyof T]?: Exclude<T[K], undefined> } {
  return Object.fromEntries(Object.entries(fields).filter(([, value]) => value !== undefined)) as {
    [K in keyof T]?: Exclude<T[K], undefined>
  }
}

function planOf(route: Route, held: WebhookPlan | undefined, sources: Sources): WebhookPlan {
  const connection = route.auth.connection ?? ''
  const events = [...(held?.events ?? []), ...Object.keys(route.events?.on ?? {})]
  return {
    connection,
    path: route.address,
    events: [...new Set(events)].sort(),
    ...defined({
      secretKey: route.signing?.secret,
      registration: sources.declared.get(connection),
    }),
    person: sources.connections.connections[connection]?.signIn?.kind === 'person',
  }
}

/**
 * Every signed webhook route of a built project, one plan per connection and path, its subscribed events joined and
 * sorted. Names only: no secret value is read.
 */
export function webhookPlans(root: string): WebhookPlan[] {
  const connections = connectionsIn(root)
  if (connections === undefined) return []
  const sources = { connections, declared: registrations(root, connections) }
  const plans = new Map<string, WebhookPlan>()
  for (const route of webhookRoutes(root)) {
    const key = `${route.auth.connection ?? ''} ${route.address}`
    plans.set(key, planOf(route, plans.get(key), sources))
  }
  return [...plans.values()]
}

/** What the paste lines and the address are written from: a plan's names, and its package's reason, if any. */
export type PastedPlan = Pick<WebhookPlan, 'connection' | 'path' | 'events' | 'person'> & {
  readonly secretKey?: string
  readonly registration?: { readonly manual?: string }
}

/** The address a vendor sends a webhook to: the guard's public address and the route's path. */
export const webhookAddress = (publicAddress: string, plan: PastedPlan): string =>
  `${publicAddress.replace(/\/+$/u, '')}${plan.path}`

/** Whether the guard may register a plan through the vendor's API with the connection's existing credential. */
export const registersByApi = (plan: WebhookPlan): boolean =>
  plan.registration?.api !== undefined && !plan.person

/**
 * The exact lines an operator pastes into the vendor's settings: the address and every event, and why the guard did
 * not register it itself.
 */
export function pasteLines(plan: PastedPlan, publicAddress: string | undefined): string[] {
  const address =
    publicAddress === undefined
      ? `<the guard's public address, set with --console>${plan.path}`
      : webhookAddress(publicAddress, plan)
  const events = plan.events.length === 0 ? 'every event it sends' : plan.events.join(', ')
  const why =
    plan.registration?.manual ??
    (plan.person
      ? 'This connection signs in as a person, so the guard does not register its webhook on its own.'
      : 'Its package declares no registration through the vendor API.')
  return [
    `  Paste in the vendor's webhook settings for ${plan.connection}:`,
    `    Address: ${address}`,
    `    Events: ${events}`,
    `    ${why}`,
  ]
}
