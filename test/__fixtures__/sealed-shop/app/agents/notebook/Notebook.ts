import { z } from 'zod'
import { Agent, type AgentFlow } from 'baori'

import { Faq } from '../../knowledge/Faq.js'
import { Notes } from '../../memory/Notes.js'
import { Sees } from '../../tools/Sees.js'

export default class Notebook extends Agent {
  override readonly input = z.strictObject({
    customerId: z.string().meta({ trusted: true }),
    name: z.string().optional().meta({ dataClass: 'personal' }),
    question: z.string(),
  })
  override readonly output = z.object({})

  override flow(): AgentFlow {
    return this.recall(Notes)
      .about((c) => c.input.customerId)
      .search(Faq)
      .for((c) => c.input.question)
      .step(Sees)
      .with((c) => ({ notes: c.notes, faq: c.faq }))
      .remember(Notes)
      .with((c) => ({ name: c.input.name }))
      .increment('contacts')
  }
}
