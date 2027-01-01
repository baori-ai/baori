import { Agent, step, type AgentFlow, type LoopCtx } from 'baori'

import { LeadList as Leads, SortedLeads, type ListedLead } from '../../schemas/LeadList.js'
import { SortLead } from '../../steps/SortLead.js'
import { TidyList } from '../../steps/TidyList.js'

/** A loop agent: the same line runs for each lead, and a run that stops halfway goes on with the leads left. */
export default class LeadList extends Agent {
  readonly title = 'Go through a list of leads and say who to answer first'
  readonly input = Leads
  readonly output = SortedLeads

  flow(): AgentFlow {
    return this.step(TidyList)
      .with((c) => c.input)
      .each(
        'sorted',
        (c) => c.list,
        () => [step(SortLead).with((c: LoopCtx<ListedLead>) => c.item)],
      )
      .keyedBy('id')
      .output((c) => ({
        first: c.sorted.filter(({ verdict }) => verdict.first).map(({ verdict }) => verdict.id),
        later: c.sorted.filter(({ verdict }) => !verdict.first).map(({ verdict }) => verdict.id),
      }))
  }
}
