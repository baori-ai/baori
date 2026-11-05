import { z } from 'zod'

import { Agent, type AgentFlow } from '../../../src/index.js'
import { FarAway } from './app/tools/FarAway.js'
import { FindOrder } from './app/tools/FindOrder.js'

const AssistInput = z.object({ orderId: z.string() })
const AssistOutput = z.object({ total: z.number() })

export class Assist extends Agent {
  override readonly key = 'helped'
  override readonly title = 'Help out'
  override readonly input = AssistInput
  override readonly output = AssistOutput

  override flow(): AgentFlow {
    return this.step(FindOrder)
  }
}

export class RiskyAssist extends Agent {
  override readonly input = AssistInput
  override readonly output = AssistOutput

  override flow(): AgentFlow {
    return this.step(FindOrder)
  }
}

export class BrokenAssist extends Agent {
  override readonly input = AssistInput
  override readonly output = AssistOutput

  override flow(): AgentFlow {
    return this.step(FindOrder).with((c) => ({ orderId: c.input.orderId, extra: 1 }))
  }
}

export class RichAssist extends Agent {
  override readonly input = AssistInput
  override readonly output = AssistOutput

  override flow(): AgentFlow {
    return this.step(FindOrder)
  }
}

export class Roamer extends Agent {
  override readonly input = AssistInput
  override readonly output = z.object({ done: z.boolean() })

  override flow(): AgentFlow {
    return this.step(FarAway)
  }
}
