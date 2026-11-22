import { z } from 'zod'

import { CodeStep } from 'baori'

/** What one daily watch found: the stuck things with kind and age in days, and the unhandled count. */
export const Found = z.object({
  stuck: z.array(z.object({ id: z.string(), kind: z.string(), days: z.number() })),
  unhandled: z.number(),
})
export type Found = z.infer<typeof Found>

/** A stuck thing as the watch reads it. */
export interface Stuck {
  readonly id: string
  readonly kind: string
  readonly days: number
}

/** Happenings no agent handles, by count. */
export interface Unhandled {
  readonly count: number
}

interface Reads {
  readonly stuck: readonly Stuck[]
  readonly unhandled: readonly Unhandled[]
}

/** The watch's one answer, kept in the run record. */
export const found = ({ stuck, unhandled }: Reads): Found => ({
  stuck: stuck.map(({ id, kind, days }) => ({ id, kind, days })),
  unhandled: unhandled.reduce((sum, { count }) => sum + count, 0),
})

export class Summarise extends CodeStep {
  override readonly key = 'found'
  override readonly title = 'Sum up what the rules found'
  override readonly output = Found

  override run(reads: Reads): Found {
    return found(reads)
  }
}
