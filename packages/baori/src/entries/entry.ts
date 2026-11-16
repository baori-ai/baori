import { groupSettings, type GroupOptions } from './group.js'
import { kebabCase } from '../names.js'
import {
  record,
  withGroup,
  type AgentClass,
  type KnowledgeClass,
  type Recorded,
} from './recorder.js'
import { Schedule } from './Schedule.js'
import { parseRepeatWindow } from './rate-limit.js'
import { checkedPath, checkedSource, parseWay } from './ways.js'

/**
 * What registering a way in gives back: .public() marks it open to a call with no key, and
 * .repeatWindow('12 hours') sets how long a repeated call answers the run it first started.
 */
export interface EntryHandle {
  public(): EntryHandle
  repeatWindow(text: string): EntryHandle
}

/**
 * What entry.webhook gives back: .signedWith(connection) names whose secret signs it, and
 * .on('contact.creation') subscribes the agent to events its connection's package declares, one run each.
 */
export interface WebhookHandle {
  signedWith(connection: string): WebhookHandle
  on(...events: string[]): WebhookHandle
  repeatWindow(text: string): WebhookHandle
}

function windowed(routes: readonly Recorded[], text: string): void {
  parseRepeatWindow(text)
  for (const route of routes) route.repeatWindow = text
}

function handle(routes: readonly Recorded[]): EntryHandle {
  const opened: EntryHandle = {
    public() {
      for (const route of routes) route.open = true
      return opened
    },
    repeatWindow(text) {
      windowed(routes, text)
      return opened
    },
  }
  return opened
}

function ways(list: readonly string[], agent: AgentClass): EntryHandle {
  return handle(
    list.map((way) => {
      const read = parseWay(way)
      return record({ ...read, agent })
    }),
  )
}

function http(path: string, agent: AgentClass): EntryHandle {
  return handle([record({ kind: 'http', path: checkedPath(path), agent })])
}

function mcp(agent: AgentClass): EntryHandle {
  return handle([record({ kind: 'mcp', agent })])
}

function webhook(source: string, agent: AgentClass): WebhookHandle {
  const route = record({ kind: 'webhook', source: checkedSource(source), agent })
  const signed: WebhookHandle = {
    signedWith(connection) {
      route.signedWith = connection
      return signed
    },
    on(...events) {
      route.on = [...(route.on ?? []), ...events]
      return signed
    },
    repeatWindow(text) {
      windowed([route], text)
      return signed
    },
  }
  return signed
}

function isKnowledge(cls: AgentClass | KnowledgeClass): cls is KnowledgeClass {
  for (let at: unknown = cls; typeof at === 'function'; at = Object.getPrototypeOf(at)) {
    if (at.name === 'Knowledge') return true
  }
  return false
}

function setOf(cls: KnowledgeClass): string {
  const own = kebabCase(cls.name)
  return cls.packageName === undefined ? own : `${cls.packageName}/${own}`
}

function schedule(agent: AgentClass | KnowledgeClass): Schedule {
  const draft = {}
  if (isKnowledge(agent)) record({ kind: 'sync', agent, set: setOf(agent), schedule: draft })
  else record({ kind: 'schedule', agent, schedule: draft })
  return new Schedule(draft)
}

function group(options: GroupOptions, body: () => void): EntryHandle {
  return handle(withGroup(groupSettings(options), body))
}

/**
 * Registers ways into an agent from a file in entries/: entry(['http:/refunds', 'mcp'], Refund),
 * entry.http('/refunds', Refund), entry.mcp(Refund),
 * entry.webhook('zendesk', Refund).signedWith('zendesk'), with .on('ticket.created') for one run per event, or
 * entry.schedule(NightlyReport).daily().at(6).in('Europe/Amsterdam'), the same verbs syncing a knowledge
 * set as entry.schedule(Policies).daily().at(3); entry.group({ prefix, by,
 * rateLimit, burst }, () => { ... }) shares its settings with every way its body registers.
 */
export const entry: typeof ways & {
  http: typeof http
  mcp: typeof mcp
  webhook: typeof webhook
  schedule: typeof schedule
  group: typeof group
} = Object.assign(ways, { http, mcp, webhook, schedule, group })
