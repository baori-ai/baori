import { z } from 'zod'
import { Agent, tool, type AgentFlow } from 'baori'

import { PostComment } from '../../approvals/PostComment.js'

export default class Comment extends Agent {
  override readonly input = z.strictObject({ ticket: z.number().int(), body: z.string() })
  override readonly output = z.object({ ticket: z.number(), done: z.boolean() })

  override flow(): AgentFlow {
    return this.step(tool('zendesk-tickets/get-ticket'))
      .with((c) => ({ ticket_id: c.input.ticket }))
      .approval(PostComment)
      .step(tool('zendesk-tickets/add-comment'))
      .with((c) => ({ ticket_id: c.input.ticket, ticket: { comment: { body: c.input.body } } }))
      .output((c) => ({ ticket: c.input.ticket, done: true }))
  }
}
