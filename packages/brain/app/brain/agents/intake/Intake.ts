import { z } from 'zod'

import { Agent, Flow, step, tool, type AgentFlow } from 'baori'

import { Batch, CountBatch, type FiledResult } from '../../steps/CountBatch.ts'

interface Start {
  readonly input: Record<string, never>
}

interface Page {
  readonly pictureFile: unknown
}

/**
 * Files the queued happenings: the guard reads picture-take page by page and keeps a checkpoint per page, each
 * happening is filed once, and the batch is counted. A happening that fails is parked by picture-file with its error.
 */
export default class Intake extends Agent {
  override readonly title = 'File the happenings'
  override readonly input = z.strictObject({})
  override readonly output = Batch

  override flow(): AgentFlow {
    return new Flow<Start, never>()
      .each('happenings', tool('baori/picture-take'), () => [
        step(tool('baori/picture-file')).with((c: { readonly item: unknown }) => ({
          happening: c.item,
        })),
      ])
      .keyedBy('id')
      .step(CountBatch)
      .with((c: { readonly happenings: readonly Page[] }) => ({
        results: c.happenings.map((one) => one.pictureFile as FiledResult),
      }))
      .output((c: { readonly batch: Batch }) => ({
        filed: c.batch.filed,
        duplicate: c.batch.duplicate,
        failed: c.batch.failed,
      }))
  }
}
