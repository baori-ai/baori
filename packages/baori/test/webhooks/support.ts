import { chmodSync, copyFileSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

import type { ConnectSeams } from '../../src/cli/connections/connect-command.js'
import type { WebhookGuard, WebhookState } from '../../src/cli/connections/webhook-register.js'
import { doctorCommand } from '../../src/cli/doctor/doctor-command.js'
import { doctorFlagsOf } from '../../src/cli/parse-flags.js'
import { keep } from '../cli-support.js'

const packages = fileURLToPath(new URL('../../../', import.meta.url))
export const PUBLIC = 'https://guard.example.com'
export const ADDRESS = `${PUBLIC}/webhooks/billing`
export const EVENTS = ['charge.refunded', 'invoice.paid']
export const NOW = new Date('2026-11-17T12:00:00Z')
export const SCOPE = 'write access to webhook endpoints'

const connection = (driver: string, key: string) => ({
  driver,
  settings: {},
  env: [{ setting: 'key', key, fallback: false }],
  hosts: ['api.example'],
})

const event = { type: 'object', required: ['id'], properties: { id: { type: 'string' } } }

/** A signed webhook way in of a connection, as a build compiles it. */
export const route = (source: string, secret: string, on: readonly string[]): object => ({
  kind: 'webhook',
  source,
  address: `/webhooks/${source}`,
  agent: 'refund',
  file: 'entries/agents.ts',
  auth: { kind: 'signature', connection: source },
  public: false,
  signing: {
    scheme: 'stripe',
    connection: source,
    secret,
    tolerance: 300,
    deliveryId: { field: 'id' },
  },
  events: {
    type: { field: 'type' },
    id: { field: 'id' },
    on: Object.fromEntries(on.map((name) => [name, event])),
  },
})

/** A built project holding the shipped Stripe and WooCommerce packages, one webhook each. */
export function project(env = ''): { root: string; drop: () => void } {
  const root = mkdtempSync(join(tmpdir(), 'baori-webhooks-'))
  const dependencies: Record<string, string> = {}
  for (const name of ['stripe', 'woocommerce']) {
    const folder = join(root, 'node_modules', '@baori', `connector-${name}`)
    mkdirSync(folder, { recursive: true })
    copyFileSync(join(packages, `connector-${name}`, 'package.json'), join(folder, 'package.json'))
    dependencies[`@baori/connector-${name}`] = '*'
  }
  writeFileSync(join(root, 'package.json'), JSON.stringify({ name: 'shop', dependencies }))
  mkdirSync(join(root, '.baori', 'plans'), { recursive: true })
  const connections = {
    billing: connection('stripe', 'STRIPE_API_KEY'),
    shop: connection('woocommerce', 'WOOCOMMERCE_KEY'),
  }
  writeFileSync(
    join(root, '.baori', 'connections.json'),
    JSON.stringify({ format: 1, connections }),
  )
  const routes = [
    route('billing', 'STRIPE_WEBHOOK_SECRET', ['invoice.paid']),
    {
      ...route('billing', 'STRIPE_WEBHOOK_SECRET', ['charge.refunded']),
      agent: 'other',
    },
    route('shop', 'WOOCOMMERCE_WEBHOOK_SECRET', ['order.created']),
  ]
  writeFileSync(join(root, '.baori', 'entries.json'), JSON.stringify({ entries: 1, routes }))
  writeFileSync(join(root, '.env'), env)
  return {
    root,
    drop: () => {
      rmSync(root, { recursive: true, force: true })
    },
  }
}

/** A fixture vendor behind a stand-in guard: it holds what was registered, by address. */
/** What the fixture vendor holds and was asked. */
export interface Vendor {
  readonly ask: WebhookGuard
  readonly asked: string[]
  readonly held: Map<string, readonly string[]>
}

export function vendor(answers: Partial<Record<'register' | 'state', WebhookState>> = {}): Vendor {
  const held = new Map<string, readonly string[]>()
  const asked: string[] = []
  const ask: WebhookGuard = (verb, plan, address) => {
    asked.push(`${verb} ${plan.connection} ${address} ${plan.events.join(',')}`)
    const scripted = answers[verb]
    if (scripted !== undefined) return scripted
    if (verb === 'state') return held.has(address) ? { state: 'registered' } : { state: 'missing' }
    const created = !held.has(address)
    held.set(address, plan.events)
    return { state: 'registered', ...(created && { created, stored: true }) }
  }
  return { ask, asked, held }
}

export const seams = (ask: WebhookGuard): ConnectSeams => ({
  webhooks: () =>
    Promise.resolve({
      ask,
      done: () => {
        return undefined
      },
    }),
})

export async function doctor(root: string, args: readonly string[] = []): Promise<string[]> {
  const io = keep(root)
  await doctorCommand({ ...doctorFlagsOf(['--console', PUBLIC, ...args]), now: () => NOW }, io, {})
  return io.lines
}

/** A real executable standing in for the guard binary: it records its arguments and whether the key reached it. */
export function standIn(root: string, answer: string, status = 0): string {
  const file = join(root, 'stand-in-guard')
  const said = join(root, 'said')
  writeFileSync(
    file,
    `#!/bin/sh\necho "$@" > "${said}"\n[ -n "$STRIPE_API_KEY" ] && echo key-present >> "${said}"\necho '${answer}'\necho 'the guard refused' >&2\nexit ${String(status)}\n`,
  )
  chmodSync(file, 0o755)
  return file
}
