import { z } from 'zod'
import { Agent, tool, type AgentFlow } from 'baori'

import { OpenIssue } from '../../approvals/OpenIssue.js'
import { SendReply } from '../../approvals/SendReply.js'

export default class Ticket extends Agent {
  override readonly input = z.strictObject({
    id: z.string(),
    query: z.string(),
    title: z.string(),
    body: z.string(),
  })
  override readonly output = z.object({ ticket: z.string(), done: z.boolean() })

  override flow(): AgentFlow {
    return this.step(tool('tracker/search-issues'))
      .with((c) => ({ query: c.input.query }))
      .step(tool('desk/get-ticket'))
      .with((c) => ({ id: c.input.id }))
      .approval(OpenIssue)
      .step(tool('tracker/create-issue'))
      .with((c) => ({ title: c.input.title }))
      .approval(SendReply)
      .step(tool('desk/create-reply'))
      .with((c) => ({ id: c.input.id, body: c.input.body }))
      .output((c) => ({ ticket: c.input.id, done: true }))
  }
}
