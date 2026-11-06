import { z } from 'zod'
import { Agent, type AgentFlow } from 'baori'

import { WritesInside, WritesOutside } from '../../tools/shop.js'

export default class Outside extends Agent {
  override readonly input = z.object({ target: z.string() })
  override readonly output = z.object({})

  override flow(): AgentFlow {
    return this.step(WritesInside).step(WritesOutside)
  }
}
