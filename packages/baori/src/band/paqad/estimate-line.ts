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
  if (live.startedAt === null) {
    if (live.estimateUnknown === true) return PAQAD_UNKNOWN
    return shown === null ? null : `Estimate ${shown}`
  }
  const elapsedMs = now.getTime() - live.startedAt.getTime()
  const elapsed = `Elapsed ${duration(elapsedMs)}`
  if (live.estimateUnknown === true) return `${elapsed}, estimate: ${PAQAD_UNKNOWN}`
  if (range === null || shown === null) return elapsed
  return elapsedMs <= range.highMs
    ? `${elapsed}, estimate ${shown}`
    : `${elapsed}, past the estimate of ${shown}`
}

function buildLine(live: PaqadLive): string {
  const stage = live.lastStage
  if (live.stageUnknown === true) return PAQAD_UNKNOWN
  return stage === null
    ? PAQAD_NOT_AVAILABLE
    : `Build: ${stage.stage}, ${stage.status} (checks by Paqad)`
}

/**
 * The Paqad lines of the band, in order: the Paused status when paused (the band puts Waiting on you before
 * it), the elapsed and estimate line, then the Build line. No data and unknown keep their one line each. A
 * damaged ledger file turns only its own part into `Paqad status unknown`, so the paused and elapsed parts stay.
 */
export function paqadLines(read: PaqadRead<PaqadLive>, now: Date, zone: string): readonly string[] {
  if (read.status === 'none') return [PAQAD_NOT_AVAILABLE]
  if (read.status === 'unknown') return [PAQAD_UNKNOWN]
  const live = read.value
  const lines = [pausedLine(live, now, zone), elapsedLine(live, now), buildLine(live)]
  return lines.filter(
    (line, at): line is string =>
      line !== null && !(line === PAQAD_UNKNOWN && lines[at - 1] === line),
  )
}
