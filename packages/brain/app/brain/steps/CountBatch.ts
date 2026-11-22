import { z } from 'zod'

import { CodeStep } from 'baori'

/** What one filed happening came back as. */
export interface FiledResult {
  readonly status: 'filed' | 'duplicate' | 'failed'
}

/** The batch's counts: filed, duplicate and failed. */
export const Batch = z.object({ filed: z.number(), duplicate: z.number(), failed: z.number() })
export type Batch = z.infer<typeof Batch>

/** Counts what each happening of one intake tick came back as, so the run record logs the batch. */
export const countBatch = (results: readonly FiledResult[]): Batch => ({
  filed: results.filter(({ status }) => status === 'filed').length,
  duplicate: results.filter(({ status }) => status === 'duplicate').length,
  failed: results.filter(({ status }) => status === 'failed').length,
})

export class CountBatch extends CodeStep {
  override readonly key = 'batch'
  override readonly title = 'Count the batch'
  override readonly output = Batch

  override run({ results }: { readonly results: readonly FiledResult[] }): Batch {
    return countBatch(results)
  }
}
