import { z } from 'zod'

import { Agent, tool, type AgentFlow } from 'baori'

import type { Measures, StuckThing, Unhandled } from '../../brief.ts'
import { Brief as BriefOut, WriteBrief } from '../../steps/WriteBrief.ts'

interface Reads {
  readonly pictureMeasures: unknown
  readonly pictureStuck: unknown
  readonly pictureUnhandled: unknown
}

/** Writes the weekly brief from the picture; every read is a read tool, and the brief names no person. */
export default class Brief extends Agent {
  override readonly title = 'Write the weekly brief'
  override readonly input = z.strictObject({})
  override readonly output = BriefOut

  override flow(): AgentFlow {
    return this.step(tool('baori/picture-measures'))
      .step(tool('baori/picture-stuck'))
      .step(tool('baori/picture-unhandled'))
      .step(WriteBrief)
      .with((c: Reads) => ({
        measures: c.pictureMeasures as Measures,
        stuck: (c.pictureStuck as { stuck: StuckThing[] }).stuck,
        unhandled: (c.pictureUnhandled as { unhandled: Unhandled[] }).unhandled,
      }))
      .output((c) => ({
        measures: c.brief.measures,
        stuck: c.brief.stuck,
        unhandled: c.brief.unhandled,
        text: c.brief.text,
      }))
  }
}
