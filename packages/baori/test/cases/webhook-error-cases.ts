import { entry, type CatalogCode } from '../../src/index.js'
import { routeOf } from '../../src/compile/entries/compile-entries.js'
import { loadProject } from '../../src/project/load-project.js'
import { rootOf } from '../__fixtures__/compile.js'
import { Base } from '../__fixtures__/shop/base.js'
import { crossOf, http, registers } from '../entry-error-cases.js'

const hook = {
  ...http,
  kind: 'webhook' as const,
  source: 'zendesk',
  address: '/webhooks/zendesk',
  auth: { kind: 'signature' as const, connection: 'zendesk' },
}

const webhookOf = (signedWith: string | undefined) => async () => {
  const project = await loadProject(rootOf('entries-shop'))
  const found = {
    kind: 'webhook',
    source: 'zendesk',
    agent: 'alpha',
    file: 'entries/a.ts',
    cls: 'Alpha',
  }
  return routeOf(project, {
    ...found,
    open: false,
    ...(signedWith === undefined ? {} : { signedWith }),
  })
}

const unsubscribable = async (): Promise<unknown> => {
  const project = await loadProject(rootOf('entries-shop'))
  const signing = {
    scheme: 'hmac-sha256',
    secret: 'ZENDESK_WEBHOOK_SECRET',
    deliveryId: { header: 'X-Id' },
  }
  const zendesk = { driver: 'webhook', settings: {}, env: [], signing }
  const connections = { format: 1, connections: { zendesk } }
  const found = {
    kind: 'webhook',
    source: 'zendesk',
    agent: 'alpha',
    file: 'entries/a.ts',
    cls: 'Alpha',
  }
  return routeOf({ ...project, connections } as never, {
    ...found,
    open: false,
    signedWith: 'zendesk',
    on: ['ticket.created'],
  })
}

const subscribed = {
  ...hook,
  events: {
    type: { field: 'type' },
    id: { field: 'id' },
    on: { 'ticket.created': { type: 'object' as const, required: [], properties: {} } },
  },
}

/** The catalog cases of signed webhooks, burst and the repeat window (AC-23). */
export const webhookCases: readonly (readonly [CatalogCode, string, () => Promise<unknown>])[] = [
  [
    'entry-webhook-string',
    'a webhook way string',
    registers(() => entry(['webhook:zendesk'], Base)),
  ],
  ['entry-unsigned-webhook', 'a webhook with no signedWith', webhookOf(undefined)],
  ['entry-webhook-connection', 'a webhook signed by no connection', webhookOf('nowhere')],
  [
    'entry-duplicate-source',
    'two webhooks for one source',
    crossOf([hook, { ...hook, file: 'entries/b.ts' }]),
  ],
  ['entry-undeclared-event', 'an event its package does not declare', unsubscribable],
  [
    'entry-event-twice',
    'one event routed twice to one agent',
    crossOf([subscribed, { ...subscribed, file: 'entries/b.ts' }]),
  ],
  [
    'entry-webhook-path',
    'an http path under /webhooks',
    crossOf([{ ...http, address: '/webhooks/x' }]),
  ],
  [
    'entry-bad-burst',
    'a burst below the count',
    registers(() => entry.group({ rateLimit: '60/min', burst: 10 }, () => undefined)),
  ],
  [
    'entry-bad-repeat-window',
    'a repeat window in weeks',
    registers(() => entry.http('/x', Base).repeatWindow('2 weeks')),
  ],
  ['entry-bad-way', 'a way in with no slash', registers(() => entry.http('refunds', Base))],
]
