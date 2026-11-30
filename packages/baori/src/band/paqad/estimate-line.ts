import { clock, duration } from './format.js'
import type { PaqadLive, PaqadRead } from './types.js'

const PAQAD_NOT_AVAILABLE = 'Paqad status not available'
const PAQAD_UNKNOWN = 'Paqad status unknown'

function pausedLine(live: PaqadLive, now: Date, zone: string): string | null {
  if (live.paused === null) return null
  const at = live.paused.resumesAt
  if (at === null) return 'Paused, resume time not known'
  return at.getTime() > now.getTime()
    ? `Paused, resumes at ${clock(at, now, zone)}`
    : `Paused, resume was due at ${clock(at, now, zone)}`
}

function elapsedLine(live: PaqadLive, now: Date): string | null {
  const range = live.estimate
  const shown = range === null ? null : `${duration(range.lowMs)} to ${duration(range.highMs)}`
  if (live.startedAt === null) return shown === null ? null : `Estimate ${shown}`
  const elapsedMs = now.getTime() - live.startedAt.getTime()
  const elapsed = `Elapsed ${duration(elapsedMs)}`
  if (range === null || shown === null) return elapsed
  return elapsedMs <= range.highMs
    ? `${elapsed}, estimate ${shown}`
    : `${elapsed}, past the estimate of ${shown}`
}

/**
 * The Paqad lines of the band, in order: the Paused status when paused (the band puts Waiting on you before
 * it), the elapsed and estimate line, then the Build line. No data and unknown keep their one line each.
 */
export function paqadLines(read: PaqadRead<PaqadLive>, now: Date, zone: string): readonly string[] {
  if (read.status === 'none') return [PAQAD_NOT_AVAILABLE]
  if (read.status === 'unknown') return [PAQAD_UNKNOWN]
  const live = read.value
  const stage = live.lastStage
  return [
    pausedLine(live, now, zone),
    elapsedLine(live, now),
    stage === null
      ? PAQAD_NOT_AVAILABLE
      : `Build: ${stage.stage}, ${stage.status} (checks by Paqad)`,
  ].filter((line): line is string => line !== null)
}
