import { z } from 'zod'

import { CodeStep } from 'baori'

import { LeadList, ListedLead } from '../schemas/LeadList.js'

export class TidyList extends CodeStep {
  readonly key = 'list'
  readonly title = 'Keep each lead of the list once'
  readonly input = LeadList
  readonly output = z.object({ leads: z.array(ListedLead) })

  run({ leads }: LeadList): { leads: ListedLead[] } {
    return { leads: [...new Map(leads.map((lead) => [lead.id, lead])).values()] }
  }
}
