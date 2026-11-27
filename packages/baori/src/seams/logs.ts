/**
 * The run log seam (FR-17): what the laptop asks of a server's run log and what it gets back. The read is signed by a
 * person; the road client sends it and returns the answer as the contract names it.
 */
import type { RunLog } from '@baori/contract'

export type { RunLog }
export type RunLogRun = RunLog['runs'][number]
export type RunLogStep = RunLogRun['steps'][number]
export type RunLogAnswer = NonNullable<RunLogStep['answer']>

/** What a person asks to read: the environment, how many runs, and optionally one run or the runs after a cursor. */
export interface RunLogQuery {
  readonly environment: string
  /** 1 to 50. */
  readonly limit: number
  readonly runId?: string
  readonly since?: string
}

/** The run log the server answered: the runs, newest first, and the cursor of the next page when there is one. */
export type RunLogReply = RunLog

/** The media type of the signed run log read. */
export const runLogReadType = 'application/vnd.baori.run-log-read.v1+json'
