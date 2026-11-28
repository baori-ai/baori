import { z } from 'zod'

import { Agent, tool, type AgentFlow } from 'baori'

const listEvents = tool('calendar/list-events')

export default class Calendar extends Agent {
  readonly title = 'Read my calendar'
  readonly input = z.strictObject({})
  readonly output = z.object({})

  flow(): AgentFlow {
    return this.step(listEvents)
  }
}
