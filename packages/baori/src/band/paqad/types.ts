/**
 * What a read of a Paqad file gives: `ok` with its value; `none` for a missing file or no live session, which is no
 * data; `unknown` for an unknown major, a shape that does not match, or a file that does not parse.
 */
export type PaqadRead<T> =
  | { readonly status: 'ok'; readonly value: T }
  | { readonly status: 'none' }
  | { readonly status: 'unknown' }

export interface PaqadRange {
  readonly lowMs: number
  readonly highMs: number
}

export interface PaqadLive {
  readonly changeId: string | null
  /** The hud's workflow.started_at. */
  readonly startedAt: Date | null
  /** The hud's estimate.total, else the total of the ledger's estimate.json. */
  readonly estimate: PaqadRange | null
  readonly paused: { readonly resumesAt: Date | null } | null
  readonly lastStage: { readonly stage: string; readonly status: string } | null
  /** The ledger's estimate.json was damaged: only the estimate part reads unknown. */
  readonly estimateUnknown?: boolean
  /** The ledger's stage-evidence.jsonl was damaged or too big: only the Build part reads unknown. */
  readonly stageUnknown?: boolean
}

export const NONE = { status: 'none' } as const
export const UNKNOWN = { status: 'unknown' } as const
