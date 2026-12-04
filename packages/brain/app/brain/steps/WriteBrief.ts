import { z } from 'zod'

import { CodeStep } from 'baori'

import { composeBrief, type Measures, type StuckThing, type Unhandled } from '../brief.ts'

const Counted = z.object({ id: z.string(), kind: z.string(), days: z.number() })

/** The weekly brief: its measures, what is stuck, the unhandled count and the text a person reads. */
export const Brief = z.object({
  measures: z.object({
    things: z.number(),
    groups: z.array(z.object({ group: z.string(), count: z.number() })),
    kinds: z.array(z.object({ kind: z.string(), count: z.number() })),
    queued: z.number(),
    joinFlags: z.number(),
  }),
  stuck: z.array(Counted),
  unhandled: z.number(),
  text: z.string(),
})
export type Brief = z.infer<typeof Brief>

interface Reads {
  readonly measures: Measures
  readonly stuck: readonly StuckThing[]
  readonly unhandled: readonly Unhandled[]
}

export class WriteBrief extends CodeStep {
  override readonly key = 'brief'
  override readonly title = 'Write the weekly brief'
  override readonly output = Brief

  override run({ measures, stuck, unhandled }: Reads): Brief {
    return composeBrief(measures, stuck, unhandled)
  }
}
