import { nestedGroup } from '../errors/entries.js'
import type { Agent } from '../steps/Agent.js'

/** An agent class as entries files name it. */
export type AgentClass = new () => Agent

/** A knowledge class as entry.schedule names it for a sync. */
export type KnowledgeClass = (new () => object) & { readonly packageName?: string | undefined }

/** The kinds of way in an entries file can register. */
type WayKind = 'http' | 'mcp' | 'schedule' | 'sync' | 'webhook'

/** The settings a group shares with every way registered in its body. */
export interface GroupSettings {
  readonly prefix?: string
  readonly by: string
  readonly rateLimit?: string
  readonly burst?: number
}

/** The schedule of a scheduled way, as its verbs set it. */
export interface ScheduleDraft {
  cadence?: string
  every?: number
  hour?: number
  minute?: number
  zone?: string
}

/** One way in as an entries file registered it, before the compiler checks it. */
export interface Recorded {
  readonly kind: WayKind
  readonly agent: AgentClass | KnowledgeClass
  readonly path?: string
  /** For a sync: the knowledge set's grant name. */
  readonly set?: string
  readonly group?: GroupSettings
  readonly schedule?: ScheduleDraft
  readonly source?: string
  signedWith?: string
  /** For a webhook: the events it subscribes to with .on, each starting its own run. */
  on?: string[]
  repeatWindow?: string
  open: boolean
}

interface Book {
  routes: Recorded[]
  group: GroupSettings | undefined
}

const KEY = Symbol.for('baori.entries')

function book(): Book {
  const holder = globalThis as unknown as Record<symbol, Book | undefined>
  const found = holder[KEY] ?? { routes: [], group: undefined }
  holder[KEY] = found
  return found
}

/** Records a way in under the group being run, if any. */
export function record(way: Omit<Recorded, 'group' | 'open'>): Recorded {
  const { group } = book()
  const recorded: Recorded = { ...way, ...(group === undefined ? {} : { group }), open: false }
  book().routes.push(recorded)
  return recorded
}

/** Runs a group body with its settings applied to every way it registers. */
export function withGroup(group: GroupSettings, body: () => void): Recorded[] {
  const outer = book().group
  if (outer !== undefined) throw nestedGroup()
  const before = book().routes.length
  book().group = group
  try {
    body()
  } finally {
    book().group = outer
  }
  return book().routes.slice(before)
}

/** Every way registered since the last take, in order; the book starts empty again. */
export function takeRecorded(): Recorded[] {
  const taken = book().routes
  book().routes = []
  return taken
}
