import { z } from 'zod'

import { CodeStep } from 'baori'

import { ListedLead } from '../schemas/LeadList.js'

/** Words that say a person wants to buy something now. */
const urgent = /\b(price|quote|today|tomorrow|this week|asap)\b/iu

export class SortLead extends CodeStep {
  readonly key = 'verdict'
  readonly title = 'Say whether this lead is answered first'
  readonly input = ListedLead
  readonly output = z.object({ id: z.string(), first: z.boolean() })

  run(lead: ListedLead): { id: string; first: boolean } {
    return { id: lead.id, first: urgent.test(lead.message) }
  }
}
