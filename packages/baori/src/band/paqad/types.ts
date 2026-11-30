export type PaqadRead<T> =
  | { readonly status: 'ok'; readonly value: T }
  | { readonly status: 'none' } // missing file or no live session: no data
  | { readonly status: 'unknown' } // unknown major, not matching, or does not parse

export interface PaqadRange {
  readonly lowMs: number
  readonly highMs: number
}

export interface PaqadLive {
  readonly changeId: string | null
  readonly startedAt: Date | null // hud workflow.started_at
  readonly estimate: PaqadRange | null // hud estimate.total, else ledger estimate.json total
  readonly paused: { readonly resumesAt: Date | null } | null
  readonly lastStage: { readonly stage: string; readonly status: string } | null
}

export const NONE = { status: 'none' } as const
export const UNKNOWN = { status: 'unknown' } as const
