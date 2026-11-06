import type { Event } from '@baori/contract'

export const READING_PACE_MS = 480

const VISIBLE = new Set([
  'RUN_STARTED',
  'STEP_STARTED',
  'STEP_FINISHED',
  'RUN_FINISHED',
  'RUN_ERROR',
])

export interface ReplayBeat {
  readonly atMs: number
  readonly event: Event
}

export function replaySchedule(events: readonly Event[]): readonly ReplayBeat[] {
  let atMs = 0
  return events.map((event) => {
    const beat = { atMs, event }
    if (VISIBLE.has(event.type)) atMs += READING_PACE_MS
    return beat
  })
}

export const liveCardRun = (state: string, pendingApprovals: number): boolean =>
  pendingApprovals > 0 || state === 'waiting' || state === 'parked' || state === 'running'
