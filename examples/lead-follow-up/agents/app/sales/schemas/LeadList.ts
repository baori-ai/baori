import { z } from 'zod'

/** One lead of a list, by the list's own id for it, with what the person wrote. */
export const ListedLead = z.strictObject({
  id: z.string().min(1).max(64),
  message: z.string().max(5000),
})

export type ListedLead = z.infer<typeof ListedLead>

/** A list of leads, such as the ones a fair or a form export gives. */
export const LeadList = z.strictObject({ leads: z.array(ListedLead).max(500) })

export type LeadList = z.infer<typeof LeadList>

/** Which leads to answer first, and which can wait, each by its id in the order of the list. */
export const SortedLeads = z.object({
  first: z.array(z.string()),
  later: z.array(z.string()),
})
