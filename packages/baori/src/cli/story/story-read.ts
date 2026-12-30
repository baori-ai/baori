import type { Event, Plan } from '@baori/contract'

import {
  storyNoGuard,
  storyNotFakes,
  storyRealModel,
  storyRunOpen,
  storyUnknownRun,
} from '../../errors/story/story-errors.js'
import { devBearer } from '../dev/dev-key.js'

/** One run's row in the guard's list, as the view shows it. */
interface StoryRow {
  readonly id: string
  readonly agent: string
  readonly state: string
  readonly pendingApprovals: number
  /** The guard's sum of the run's own model calls; called is true once a real model was called. */
  readonly cost?: { readonly called: boolean }
}

export interface StoryRead {
  readonly agent: string
  readonly run: StoryRow
  readonly plan: Plan
  readonly events: readonly Event[]
}

const OPEN = new Set(['running', 'waiting', 'parked'])
const LAST = new Set(['RUN_FINISHED', 'RUN_ERROR'])

const answerOf = async <T>(url: string, path: string): Promise<T> => {
  const answer = await fetch(`${url}${path}`, { headers: devBearer }).catch(() => {
    throw storyNoGuard(url)
  })
  if (!answer.ok) throw storyNoGuard(url)
  return (await answer.json()) as T
}

const eventOf = (frame: string): Event[] => {
  const data = frame.split('\n').find((line) => line.startsWith('data:'))
  return data === undefined ? [] : [JSON.parse(data.slice(5).trim()) as Event]
}

/** The whole frames read so far, and the part of the next one still coming. */
const framesOf = (text: string): { readonly events: Event[]; readonly rest: string } => {
  const frames = text.split('\n\n')
  const rest = frames.pop() ?? ''
  return { events: frames.flatMap(eventOf), rest }
}

const ended = (events: readonly Event[]): boolean => LAST.has(events.at(-1)?.type ?? '')

/** The run's stored events, read until its last one, since the guard keeps the stream open. */
const storedEvents = async (url: string, run: string): Promise<Event[]> => {
  const stop = new AbortController()
  const answer = await fetch(`${url}/api/runs/${encodeURIComponent(run)}/events?from=0`, {
    headers: devBearer,
    signal: stop.signal,
  })
  if (!answer.ok || answer.body === null) throw storyNoGuard(url)
  const reader = answer.body.getReader()
  const decoder = new TextDecoder()
  const events: Event[] = []
  let held = ''
  for (;;) {
    const { done, value } = await reader.read()
    const read = framesOf(held + decoder.decode(value, { stream: !done }))
    events.push(...read.events)
    held = read.rest
    if (done || ended(events)) break
  }
  stop.abort()
  return events
}

const endedRow = (rows: readonly StoryRow[], run: string): StoryRow => {
  const row = rows.find(({ id }) => id === run)
  if (row === undefined) throw storyUnknownRun(run)
  if (OPEN.has(row.state) || row.pendingApprovals > 0) throw storyRunOpen(run, row.state)
  return row
}

const realCall = (event: Event): boolean =>
  event.type === 'CUSTOM' && event.name === 'model.attempt'

/** Reads one ended run on fakes from a running guard: its row, its plan and its stored events, with no real call. */
export async function readRun(url: string, run: string): Promise<StoryRead> {
  const { mode } = await answerOf<{ readonly mode: string }>(url, '/api/agents')
  if (mode !== 'fakes') throw storyNotFakes(mode)
  const { runs } = await answerOf<{ readonly runs: readonly StoryRow[] }>(url, '/api/runs')
  const row = endedRow(runs, run)
  if (row.cost?.called === true) throw storyRealModel()
  const { plan } = await answerOf<{ readonly plan: Plan }>(
    url,
    `/api/runs/${encodeURIComponent(run)}`,
  )
  const events = await storedEvents(url, run)
  if (events.some(realCall)) throw storyRealModel()
  return { agent: row.agent, run: row, plan, events }
}
