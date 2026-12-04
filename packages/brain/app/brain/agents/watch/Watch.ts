import { z } from 'zod'

import { Agent, tool, type AgentFlow } from 'baori'

import { Found, Summarise, type Stuck, type Unhandled } from '../../steps/Summarise.js'

interface Reads {
  readonly pictureStuck: unknown
  readonly pictureUnhandled: unknown
}

/** Applies the stuck rule and the no-agent rule once a day; both are reads, so it changes nothing. */
export default class Watch extends Agent {
  override readonly title = 'Watch the picture'
  override readonly input = z.strictObject({})
  override readonly output = Found

  override flow(): AgentFlow {
    return this.step(tool('baori/picture-stuck'))
      .step(tool('baori/picture-unhandled'))
      .step(Summarise)
      .with((c: Reads) => ({
        stuck: (c.pictureStuck as { stuck: Stuck[] }).stuck,
        unhandled: (c.pictureUnhandled as { unhandled: Unhandled[] }).unhandled,
      }))
      .output((c) => ({ stuck: c.found.stuck, unhandled: c.found.unhandled }))
  }
}
